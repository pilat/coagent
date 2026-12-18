package daemon

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

type childCommitAgent struct {
	sessionbuild.Agent
	h         *harness
	rootID    int64
	entered   chan struct{}
	cancelled chan bool
	held      atomic.Bool
}

func TestKillEndsTheTokenAfterItsSubagentsJoined(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	entered := make(chan struct{})
	cancelled := make(chan bool, 1)
	connect := h.mgr.agents.connect
	h.mgr.agents.connect = func(server *agentserver.Server, token string) sessionbuild.Agent {
		return &childCommitAgent{
			Agent: connect(server, token), h: h, rootID: root,
			entered: entered, cancelled: cancelled,
		}
	}
	h.startInboxWake()
	child, err := h.mgr.Spawn(h.ctx, subagent.SpawnRequest{
		ParentID: root, AgentType: "general", Prompt: "hold child commit", Blocking: false,
	})
	require.NoError(t, err)
	waitForScenarioSignal(t, entered, "child inside its agent commit")
	agent := requireTreeAgent(t, h, root)
	h.say(root, "/kill")
	h.waitUntil("child observed cancellation", func() bool { return len(cancelled) > 0 })
	assert.True(t, <-cancelled, "the tree token remains live until the child returns")
	assert.False(t, h.mgr.HasActiveLoop(child.ChildID))
	assert.NotNil(t, h.session(root).KilledAt)
	_, present := currentTreeAgent(h, root)
	assert.False(t, present)
	_, err = agent.ListPending(h.ctx, root)
	require.ErrorContains(t, err, "the agent's token is not valid")
}

func TestKillKeepsTheTokenOfASubagentThatOutlivesIt(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "survivor-command")
	childEntered := make(chan struct{})
	childRelease := make(chan struct{})
	grandchildEntered := make(chan struct{})
	grandchildRelease := make(chan struct{})
	h := newHarness(t, harnessOptions{respond: tokenDescendantReplies(
		childEntered, childRelease, grandchildEntered, grandchildRelease, marker,
	)})
	defer closeOnce(childRelease)
	defer closeOnce(grandchildRelease)
	root := h.createRoot(nil)
	h.startInboxWake()
	child, err := h.mgr.Spawn(h.ctx, subagent.SpawnRequest{
		ParentID: root, AgentType: "general", Prompt: "TOKEN_CHILD", Blocking: false,
	})
	require.NoError(t, err)
	waitForScenarioSignal(t, childEntered, "first subagent model call")
	grandchild, err := h.mgr.Spawn(h.ctx, subagent.SpawnRequest{
		ParentID: child.ChildID, AgentType: "general", Prompt: "TOKEN_GRANDCHILD", Blocking: false,
	})
	require.NoError(t, err)
	waitForScenarioSignal(t, grandchildEntered, "background grandchild model call")
	agent := requireTreeAgent(t, h, root)
	closeOnce(childRelease)
	h.waitDelivered(child.ChildID)
	h.waitAnswer(child.ChildID, "child finished")
	h.waitAnswer(root, "root awake")
	assert.Equal(t, subagent.StateCompleted, h.link(child.ChildID).State)
	h.say(root, "/kill")
	assert.NotNil(t, h.session(root).KilledAt)
	assert.True(t, h.mgr.HasActiveLoop(grandchild.ChildID))
	assert.Same(t, agent, requireTreeAgent(t, h, root))
	_, err = agent.ListPending(h.ctx, grandchild.ChildID)
	require.NoError(t, err)
	closeOnce(grandchildRelease)
	h.waitAnswer(grandchild.ChildID, "grandchild survived")
	assert.Nil(t, h.session(grandchild.ChildID).KilledAt)
	result := toolResultForCallID(h.messages(grandchild.ChildID), "survivor-bash")
	require.NotNil(t, result)
	assert.True(t, result.ToolError)
	assert.Contains(t, result.Content, "background processes can no longer be started for this session")
	_, err = os.Stat(marker)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func (a *childCommitAgent) Commit(ctx context.Context, c sessionwire.Commit) (*sessionwire.CommitResult, error) {
	modelStep := c.ObserveBudget && c.State.Iteration != nil && *c.State.Iteration > 0
	if c.SessionID != a.rootID && modelStep && a.held.CompareAndSwap(false, true) {
		close(a.entered)
		<-ctx.Done()
		_, live := currentTreeAgent(a.h, a.rootID)
		a.cancelled <- live
	}
	return a.Agent.Commit(ctx, c)
}

func tokenDescendantReplies(
	childEntered, childRelease, grandchildEntered, grandchildRelease chan struct{},
	marker string,
) func(string, []llmwire.Message) *llmwire.Response {
	var childOnce, grandchildOnce sync.Once
	return func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "TOKEN_GRANDCHILD") {
			grandchildOnce.Do(func() {
				close(grandchildEntered)
				<-grandchildRelease
			})
			if !hasToolResultFor(messages, "bash") {
				return callReply("survivor-bash", "bash", `{"command":`+mustQuoteJSON("touch '"+marker+"'")+`}`)
			}
			return textReply("grandchild survived")
		}
		if hasUserContaining(messages, "TOKEN_CHILD") {
			childOnce.Do(func() {
				close(childEntered)
				<-childRelease
			})
			return textReply("child finished")
		}
		return textReply("root awake")
	}
}
