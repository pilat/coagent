package daemon

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AClearedRootsAgentWaitsForTheOldOne(t *testing.T) {
	t.Run("replacement waits while the agent leaves", testClearedRootWaitsForLeavingAgent)
	t.Run("a surviving descendant releases the replacement", testClearedRootRunsBesideSurvivor)
}

func testClearedRootWaitsForLeavingAgent(t *testing.T) {
	h := operatorReadHarness(t, harnessOptions{})
	leaving := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { closeOnce(release) })
	var starts atomic.Int32
	h.decorateAgent = func(server agent.Server) agent.Server {
		if starts.Add(1) == 1 {
			return &leavingTreeAgent{
				Server:  server,
				leaving: leaving,
				release: release,
			}
		}
		return server
	}
	root := h.ask("warm the agent before clear", "done")
	fixture := seedOperatorReads(t, h, root)
	cleared := make(chan int64, 1)
	errors := make(chan error, 1)
	input := lifecycleInput(h.ctx, t, h.mgr, root, "/clear")
	go func() {
		replacement, err := h.mgr.clear(h.ctx, input)
		cleared <- replacement
		errors <- err
	}()
	waitForScenarioSignal(t, leaving, "cleared root's agent holds its departure")
	replacement, err := h.store.NewestRoot(h.ctx, root)
	require.NoError(t, err)
	require.NotEqual(t, root, replacement.ID)
	h.say(replacement.ID, "answer after the previous agent leaves")
	h.waitUntil("replacement has a queued agent", func() bool { return h.treeAgent(replacement.ID) != nil })
	queued := h.treeAgent(replacement.ID)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_, err = toolCallController(t, h).OutputFile(ctx, root, fixture.outputID, 0, 100)
	require.ErrorIs(t, err, controllerapi.ErrUnavailable)
	assert.Equal(t, int32(1), starts.Load())
	assert.Same(t, queued, h.treeAgent(replacement.ID))
	assert.True(t, h.mgr.HasActiveLoop(replacement.ID))
	closeOnce(release)
	assert.Equal(t, replacement.ID, receiveRetirementValue(t, cleared))
	require.NoError(t, receiveRetirementValue(t, errors))
	h.waitAnswer(replacement.ID, "done")
	assert.Equal(t, int32(2), starts.Load())
	part, err := toolCallController(t, h).OutputFile(t.Context(), root, fixture.outputID, 0, 100)
	require.NoError(t, err)
	assert.Equal(t, []byte("sent bytes"), part.Content)
	assert.Empty(t, lossErrorRows(h, replacement.ID))
}

func testClearedRootRunsBesideSurvivor(t *testing.T) {
	childEntered := make(chan struct{})
	childRelease := make(chan struct{})
	grandchildEntered := make(chan struct{})
	grandchildRelease := make(chan struct{})
	marker := filepath.Join(t.TempDir(), "surviving-command")
	h := newHarness(t, harnessOptions{respond: tokenDescendantReplies(
		childEntered, childRelease, grandchildEntered, grandchildRelease, marker,
	)})
	links := &unreadableChildLinks{Store: h.links}
	h.mgr.links = links
	t.Cleanup(func() { closeOnce(childRelease) })
	t.Cleanup(func() { closeOnce(grandchildRelease) })
	root := h.createRoot(nil)
	h.startInboxWake()
	child, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{
		ParentID:  root,
		AgentType: "general",
		Prompt:    "TOKEN_CHILD",
		Blocking:  false,
	})
	require.NoError(t, err)
	waitForScenarioSignal(t, childEntered, "child's provider request")
	grandchild, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{
		ParentID:  child.ChildID,
		AgentType: "general",
		Prompt:    "TOKEN_GRANDCHILD",
		Blocking:  false,
	})
	require.NoError(t, err)
	waitForScenarioSignal(t, grandchildEntered, "surviving descendant's provider request")
	previous := h.treeAgent(root)
	closeOnce(childRelease)
	h.waitDelivered(child.ChildID)
	h.waitAnswer(root, "root awake")
	links.rootID.Store(root)
	replacement := clearScenarioRoot(t, h, root)
	h.reply(replacement, "new root beside the surviving descendant", "root awake")
	assert.True(t, h.mgr.HasActiveLoop(grandchild.ChildID))
	assert.Same(t, previous, h.treeAgent(root))
	assert.NotEqual(t, previous.token, h.treeAgent(replacement).token)
	closeOnce(grandchildRelease)
	h.waitAnswer(grandchild.ChildID, "grandchild survived")
	assert.Nil(t, h.session(grandchild.ChildID).KilledAt)
	_, err = os.Stat(marker)
	assert.ErrorIs(t, err, os.ErrNotExist)
}
