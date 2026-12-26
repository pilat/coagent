package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

type killedSurvivorFixture struct {
	h        *harness
	root     int64
	parent   int64
	survivor int64
	release  chan struct{}
}

func TestKillKeepsProcessAdmissionClosedWhenASurvivorReopens(t *testing.T) {
	for _, newSession := range []bool{false, true} {
		name := map[bool]string{false: "resumed survivor", true: "stored descendant opens under killed root"}[newSession]
		t.Run(name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "forbidden-command")
			fixture := heldSurvivorBelowKilledRoot(t, marker)
			first, target, prompt := fixture.h, fixture.survivor, "TOKEN_GRANDCHILD"
			if newSession {
				_, err := first.mgr.Spawn(first.ctx, sessionwire.SubagentSpawn{
					ParentID:  fixture.survivor,
					AgentType: "general",
					Prompt:    "too deep",
					Blocking:  false,
				})
				require.ErrorContains(t, err, "subagent nesting limit reached (depth 3)")
			}
			first.shutdown()
			closeOnce(fixture.release)
			if newSession {
				prompt = "NEW_KILLED_ROOT_DESCENDANT"
				var err error
				target, err = first.links.Create(first.ctx, subagent.Create{
					ProjectID:    first.projectID,
					ParentID:     fixture.parent,
					RootID:       fixture.root,
					AgentType:    "general",
					Model:        "fake-model",
					TaskCallID:   "stored-descendant",
					Depth:        2,
					State:        sessionwire.SubagentStateSpawned,
					InitialInput: prompt,
				})
				require.NoError(t, err)
			}
			second := first.restart(killedRootBashReplies(prompt, marker))
			require.NoError(t, second.mgr.Start(second.ctx))
			second.waitAnswer(target, "process admission checked")
			result := toolResultForCallID(second.messages(target), "reopened-bash")
			require.NotNil(t, result)
			assert.True(t, result.ToolError)
			assert.Contains(t, result.Content, "background processes can no longer be started for this session")
			_, err := os.Stat(marker)
			require.ErrorIs(t, err, os.ErrNotExist)
			assert.Nil(t, second.session(target).KilledAt)
		})
	}
}

func heldSurvivorBelowKilledRoot(t *testing.T, marker string) killedSurvivorFixture {
	t.Helper()
	childEntered, childRelease := make(chan struct{}), make(chan struct{})
	survivorEntered, survivorRelease := make(chan struct{}), make(chan struct{})
	h := newHarness(t, harnessOptions{respond: tokenDescendantReplies(
		childEntered, childRelease, survivorEntered, survivorRelease, marker,
	)})
	links := &unreadableChildLinks{Store: h.links}
	h.mgr.links = links
	t.Cleanup(func() {
		closeOnce(childRelease)
		closeOnce(survivorRelease)
	})
	root := h.createRoot(nil)
	h.startInboxWake()
	child, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{
		ParentID:  root,
		AgentType: "general",
		Prompt:    "TOKEN_CHILD",
		Blocking:  false,
	})
	require.NoError(t, err)
	waitForScenarioSignal(t, childEntered, "intermediate subagent inside its model")
	survivor, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{
		ParentID:  child.ChildID,
		AgentType: "general",
		Prompt:    "TOKEN_GRANDCHILD",
		Blocking:  false,
	})
	require.NoError(t, err)
	waitForScenarioSignal(t, survivorEntered, "survivor inside its model")
	require.True(t, hasUserContaining(h.messages(survivor.ChildID), "TOKEN_GRANDCHILD"))
	var accepted int
	require.NoError(t, h.db.QueryRowContext(h.ctx, `SELECT COUNT(*) FROM session_inbox
		WHERE session_id = ? AND state = 'accepted' AND accepted_message_id IS NOT NULL`, survivor.ChildID).Scan(&accepted))
	require.Equal(t, 1, accepted)
	closeOnce(childRelease)
	h.waitDelivered(child.ChildID)
	h.waitAnswer(child.ChildID, "child finished")
	h.waitAnswer(root, "root awake")
	require.Equal(t, sessionwire.SubagentStateCompleted, h.link(child.ChildID).State)
	links.rootID.Store(root)
	h.say(root, "/kill")
	require.NotNil(t, h.session(root).KilledAt)
	require.True(t, h.mgr.HasActiveLoop(survivor.ChildID))
	require.Nil(t, h.session(survivor.ChildID).KilledAt)
	h.requireInboxDrained(survivor.ChildID)
	return killedSurvivorFixture{
		h:        h,
		root:     root,
		parent:   child.ChildID,
		survivor: survivor.ChildID,
		release:  survivorRelease,
	}
}

func killedRootBashReplies(prompt, marker string) func(string, []llmwire.Message) *llmwire.Response {
	return func(_ string, messages []llmwire.Message) *llmwire.Response {
		if !hasUserContaining(messages, prompt) {
			return textReply("survivor resumed")
		}
		if !hasToolResultFor(messages, "bash") {
			return callReply("reopened-bash", "bash", mustQuoteCommand("touch '"+marker+"'"))
		}
		return textReply("process admission checked")
	}
}
