package daemon

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

type agentRightsState struct {
	counts   [3]int
	sessions []sessionwire.SessionRecord
	links    []subagent.Link
}

func TestAgentCallsStayInsideTheirRights(t *testing.T) {
	h := orchestratorModelHarness(t)
	tr := agentRightsTree(h)
	agentRightsRejectForeignCallers(t, h, tr)
	agentRightsRejectForeignTargets(t, h, tr)
	agentRightsRejectModeOff(t, h, tr, tr.root)
	_, err := h.store.SetOrchestrator(h.ctx, tr.root, true)
	require.NoError(t, err)
	agentRightsRejectModeOff(t, h, tr, tr.child)
	agentRightsRejectOrchestratorTargets(t, h, tr)
	agentRightsRejectSpawnModels(t, h, tr)
}

func agentRightsTree(h *harness) scopeTree {
	tr := scopeTree{root: h.createRoot(nil)}
	tr.child = h.createChild(tr.root, subagent.Link{TaskCallID: "rights-child", Depth: 1})
	tr.sibling = h.createChild(tr.root, subagent.Link{TaskCallID: "rights-sibling", Depth: 1})
	tr.grandchild = h.createChild(tr.child, subagent.Link{TaskCallID: "rights-grandchild", Depth: 2})
	tr.otherRoot = h.createRoot(nil)
	tr.otherChild = h.createChild(tr.otherRoot, subagent.Link{TaskCallID: "rights-other", Depth: 1})
	return tr
}

func agentRightsRejectForeignCallers(t *testing.T, h *harness, tr scopeTree) {
	t.Helper()
	agent := h.mgr.agents.of(tr.root)
	want := fmt.Sprintf("session %d is outside this agent's tree", tr.otherRoot)
	calls := map[string]func() error{
		"spawn": func() error {
			_, err := agent.Spawn(h.ctx, sessionwire.SubagentSpawn{
				ParentID:   tr.otherRoot,
				AgentType:  "general",
				Prompt:     "must not run",
				TaskCallID: "foreign-spawn",
			})
			return err
		},
		"result": func() error {
			_, err := agent.Result(h.ctx, tr.otherRoot, tr.otherChild)
			return err
		},
		"send": func() error {
			_, err := agent.SendToChild(h.ctx, tr.otherRoot, tr.otherChild, "foreign-send", "must not land")
			return err
		},
		"stop": func() error {
			_, err := agent.StopChild(h.ctx, tr.otherRoot, tr.otherChild)
			return err
		},
	}
	for name, call := range calls {
		t.Run("foreign caller/"+name, func(t *testing.T) {
			assertAgentRightsRefusal(t, h, tr, want, call)
		})
	}
}

func agentRightsRejectForeignTargets(t *testing.T, h *harness, tr scopeTree) {
	t.Helper()
	agent := h.mgr.agents.of(tr.root)
	for _, target := range []int64{tr.otherChild, tr.sibling, tr.root, tr.child} {
		t.Run(fmt.Sprintf("non-descendant/%d", target), func(t *testing.T) {
			want := fmt.Sprintf("subagent %d not found", target)
			assertAgentRightsRefusal(t, h, tr, want, func() error {
				_, err := agent.Result(h.ctx, tr.child, target)
				return err
			})
			assertAgentRightsRefusal(t, h, tr, want, func() error {
				_, err := agent.SendToChild(h.ctx, tr.child, target, "rights-send", "must not land")
				return err
			})
			assertAgentRightsRefusal(t, h, tr, want, func() error {
				_, err := agent.StopChild(h.ctx, tr.child, target)
				return err
			})
		})
	}
	t.Run("stop grandchild", func(t *testing.T) {
		want := fmt.Sprintf(
			"subagent #%d was not started by this session; you can stop only subagents you launched with task",
			tr.grandchild,
		)
		assertAgentRightsRefusal(t, h, tr, want, func() error {
			_, err := agent.StopChild(h.ctx, tr.root, tr.grandchild)
			return err
		})
	})
}

func agentRightsRejectModeOff(t *testing.T, h *harness, tr scopeTree, caller int64) {
	t.Helper()
	agent := h.mgr.agents.of(tr.root)
	want := "orchestrator mode is off for this session"
	calls := agentRightsOrchestratorCalls(h, agent, caller, tr.otherRoot)
	for name, call := range calls {
		t.Run(fmt.Sprintf("mode off/%d/%s", caller, name), func(t *testing.T) {
			assertAgentRightsRefusal(t, h, tr, want, call)
		})
	}
}

func agentRightsOrchestratorCalls(h *harness, host orchestrator.Host, caller, target int64) map[string]func() error {
	return map[string]func() error{
		"list": func() error {
			_, _, err := host.ListSessions(h.ctx, caller, "")
			return err
		},
		"send": func() error {
			_, _, err := host.SendToSession(h.ctx, caller, target, "must not land")
			return err
		},
		"spawn": func() error {
			_, _, err := host.SpawnSession(h.ctx, caller, orchestrator.SpawnRequest{
				Project: h.workDir(), Prompt: "must not run",
			})
			return err
		},
		"read": func() error {
			_, err := host.ReadSession(h.ctx, caller, target, false)
			return err
		},
		"subscribe": func() error {
			_, _, err := host.Subscribe(h.ctx, caller, target)
			return err
		},
		"unsubscribe": func() error {
			_, _, err := host.Unsubscribe(h.ctx, caller, target)
			return err
		},
		"stop": func() error {
			_, err := host.StopSession(h.ctx, caller, target)
			return err
		},
		"kill": func() error {
			_, err := host.KillSession(h.ctx, caller, target)
			return err
		},
	}
}

func agentRightsRejectOrchestratorTargets(t *testing.T, h *harness, tr scopeTree) {
	t.Helper()
	agent := h.mgr.agents.of(tr.root)
	calls := agentRightsOrchestratorCalls(h, agent, tr.root, tr.otherRoot)
	for _, name := range []string{"stop", "kill"} {
		t.Run("unowned root/"+name, func(t *testing.T) {
			want := fmt.Sprintf(
				"session #%d was not started by this session; you can stop or kill only sessions you spawned",
				tr.otherRoot,
			)
			assertAgentRightsRefusal(t, h, tr, want, calls[name])
		})
	}
	t.Run("send to self", func(t *testing.T) {
		assertAgentRightsRefusal(t, h, tr, "cannot send to this session itself", func() error {
			_, _, err := agent.SendToSession(h.ctx, tr.root, tr.root, "must not land")
			return err
		})
	})
	t.Run("read subagent", func(t *testing.T) {
		want := fmt.Sprintf("session #%d is a subagent, not a root session", tr.child)
		assertAgentRightsRefusal(t, h, tr, want, func() error {
			_, err := agent.ReadSession(h.ctx, tr.root, tr.child, false)
			return err
		})
	})
}

func agentRightsRejectSpawnModels(t *testing.T, h *harness, tr scopeTree) {
	t.Helper()
	agent := h.mgr.agents.of(tr.root)
	for _, tc := range []struct {
		name    string
		model   string
		effort  string
		message string
	}{
		{
			name:    "untagged model",
			model:   "plain",
			message: `model "plain" is not an advertised tagged candidate; choose one of: fast, deep, or omit model for the daemon's default model`,
		},
		{
			name:    "unsupported effort",
			model:   "fast",
			effort:  "high",
			message: `model fast does not accept reasoning level "high" (accepts: low, medium)`,
		},
	} {
		t.Run("spawn/"+tc.name, func(t *testing.T) {
			assertAgentRightsRefusal(t, h, tr, tc.message, func() error {
				_, _, err := agent.SpawnSession(h.ctx, tr.root, orchestrator.SpawnRequest{
					Project: h.workDir(),
					Prompt:  "must not run",
					Model:   tc.model,
					Effort:  tc.effort,
				})
				return err
			})
		})
	}
}

func assertAgentRightsRefusal(t *testing.T, h *harness, tr scopeTree, want string, call func() error) {
	t.Helper()
	before := captureAgentRightsState(t, h, tr)
	require.EqualError(t, call(), want)
	assert.Equal(t, before, captureAgentRightsState(t, h, tr))
}

func captureAgentRightsState(t *testing.T, h *harness, tr scopeTree) agentRightsState {
	t.Helper()
	var state agentRightsState
	require.NoError(t, h.db.QueryRowContext(h.ctx, `SELECT
		(SELECT COUNT(*) FROM sessions),
		(SELECT COUNT(*) FROM session_inbox),
		(SELECT COUNT(*) FROM subagent_links)`).Scan(&state.counts[0], &state.counts[1], &state.counts[2]))
	for _, id := range []int64{tr.root, tr.child, tr.sibling, tr.grandchild, tr.otherRoot, tr.otherChild} {
		record, err := h.store.GetSession(h.ctx, id)
		require.NoError(t, err)
		state.sessions = append(state.sessions, *record)
		if record.ParentID == 0 {
			continue
		}
		link, err := h.links.GetLink(h.ctx, id)
		require.NoError(t, err)
		require.NotNil(t, link)
		state.links = append(state.links, *link)
	}
	return state
}
