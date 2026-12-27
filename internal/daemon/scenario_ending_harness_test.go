package daemon

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

type heldEndingScenario struct {
	*harness
	root              int64
	target            int64
	hold              *runnerHold
	reopened          chan struct{}
	resume            chan struct{}
	descendantEntered chan struct{}
	descendantRelease chan struct{}
}

func newHeldEndingScenario(
	t *testing.T,
	child bool,
	decorateAgent ...func(agent.Server) agent.Server,
) heldEndingScenario {
	t.Helper()
	entered := make(chan struct{})
	release := make(chan struct{})
	reopened := make(chan struct{})
	resume := make(chan struct{})
	descendantEntered := make(chan struct{}, 4)
	descendantRelease := make(chan struct{})
	t.Cleanup(func() { closeOnce(release) })
	t.Cleanup(func() { closeOnce(resume) })
	t.Cleanup(func() { closeOnce(descendantRelease) })
	h := newHarness(t, harnessOptions{
		configure: withKnownModels([]string{"fake-model", "next-model"}),
		respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
			if strings.Contains(lastUserText(messages), "WAIT_DESCENDANT") {
				descendantEntered <- struct{}{}
				<-descendantRelease
				return textReply("descendant done")
			}
			if hasUserContaining(messages, "HOLD_RESTART") && toolResultForCallID(messages, "restart-step") == nil {
				closeOnce(reopened)
				<-resume
				return callReply("restart-step", "ls", `{"path":"."}`)
			}
			if strings.Contains(lastUserText(messages), "HOLD_TARGET") && !hasToolResultFor(messages, "ls") {
				closeOnce(entered)
				<-release
				return callReply("held-bootstrap", "ls", `{"path":"."}`)
			}
			return textReply("done")
		},
	})
	if len(decorateAgent) != 0 {
		h.decorateAgent = decorateAgent[0]
	}

	root := h.createRoot(nil)
	target := root
	if child {
		h.startInboxWake()
		spawned, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{
			ParentID:  root,
			AgentType: "general",
			Prompt:    "HOLD_TARGET",
			Blocking:  false,
		})
		require.NoError(t, err)
		target = spawned.ChildID
	} else {
		h.say(root, "HOLD_TARGET")
	}
	waitForScenarioSignal(t, entered, "target's first provider request")
	hold := h.holdRunner(target)
	closeOnce(release)
	waitForScenarioSignal(t, hold.entered, "target's held model request")
	return heldEndingScenario{
		harness:           h,
		root:              root,
		target:            target,
		hold:              hold,
		reopened:          reopened,
		resume:            resume,
		descendantEntered: descendantEntered,
		descendantRelease: descendantRelease,
	}
}

func (s heldEndingScenario) stopChild() <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := s.mgr.StopChild(s.ctx, s.root, s.target)
		done <- err
	}()
	waitForScenarioSignal(s.t, s.hold.cancelled, "subagent stop cancels its runner")
	return done
}

func (s heldEndingScenario) stopRoot() <-chan error {
	done := make(chan error, 1)
	go func() { done <- s.mgr.sendToSession(s.ctx, s.root, "/stop") }()
	waitForScenarioSignal(s.t, s.hold.cancelled, "root stop cancels its runner")
	return done
}
