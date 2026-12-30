package daemon

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
)

func TestScenario_AReplacedFolderKeepsBusyNeighbours(t *testing.T) {
	for _, activity := range []string{"read", "process", "subagent", "lock", "own read", "recovery"} {
		t.Run(activity, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			root := h.ask("warm the first tree", "done")
			neighbour := h.ask("warm the other tree", "done")
			previous := h.treeAgent(root)
			other := h.treeAgent(neighbour)
			require.NotNil(t, previous)
			require.NotNil(t, other)
			h.mgr.agents.mu.Lock()
			previous.process = &staleTestAgent{Agent: previous.process}
			h.mgr.agents.mu.Unlock()
			var release func()
			switch activity {
			case "lock":
				var err error
				release, err = h.mgr.trees.lock(h.ctx, neighbour)
				require.NoError(t, err)
			case "own read":
				release = h.mgr.agents.reading(previous)
			default:
				release = holdStaleActivity(t, h, neighbour, other, activity)
			}
			release = sync.OnceFunc(release)
			defer release()
			h.reply(root, "run without ending the busy tree", "done")
			assert.Same(t, previous, h.treeAgent(root))
			assert.Same(t, other, h.treeAgent(neighbour))
			assert.Empty(t, lossErrorRows(h, root))
			release()
			h.reply(root, "run after the neighbour is free", "done")
			requireBarrierSignal(t, other.gone, "idle neighbour did not leave")
			assert.NotEqual(t, previous.token, h.treeAgent(root).token)
		})
	}
}

func TestScenario_TwoStaleTreesDoNotWaitForEachOther(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	roots := []int64{h.ask("warm first", "done"), h.ask("warm second", "done")}
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	defer closeOnce(release)
	for _, root := range roots {
		entry := h.treeAgent(root)
		h.mgr.agents.mu.Lock()
		entry.process = &concurrentStaleAgent{Agent: entry.process, entered: entered, release: release}
		h.mgr.agents.mu.Unlock()
	}
	ctx, cancel := context.WithTimeout(h.ctx, 5*time.Second)
	defer cancel()
	sent := make(chan error, len(roots))
	for _, root := range roots {
		go func() { sent <- h.mgr.sendToSession(ctx, root, "run together") }()
	}
	for range roots {
		requireBarrierSignal(t, entered, "both activations must reach their mount checks")
	}
	closeOnce(release)
	for range roots {
		select {
		case err := <-sent:
			require.NoError(t, err)
		case <-ctx.Done():
			t.Fatal("concurrent sends did not finish")
		}
	}
	for _, root := range roots {
		h.waitAnswer(root, "done")
		assert.Empty(t, lossErrorRows(h, root))
		assert.Contains(t, lastUserText(h.messages(root)), "run together")
	}
}

func TestNeighbour_AnAgentThatLeftIsNotBusy(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.ask("warm a tree", "done")
	entry := h.treeAgent(root)
	h.mgr.agents.mu.Lock()
	h.mgr.agents.retire(root)
	h.mgr.agents.mu.Unlock()
	requireBarrierSignal(t, entry.gone, "retired agent did not leave")
	prepareIdleActivity(t, h, root, entry, "runner")
	ended, err := h.mgr.endIdleNeighbour(h.ctx, projectAgent{rootID: root, entry: entry})
	require.NoError(t, err)
	assert.Same(t, entry, ended)
}

func TestNeighbour_JoiningHasADeadline(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	h.agentClient(root)
	previous := h.treeAgent(root)
	record := h.session(root)
	e := &shutdownDeadlineEnvironment{
		Service:  h.mgr.agents.environments,
		programs: make(chan *shutdownDeadlineAgent, 1),
	}
	h.mgr.agents.environments = e
	other := h.createRoot(nil)
	h.agentClient(other)
	program := <-e.programs
	defer program.Kill()
	require.NotNil(t, h.treeAgent(other))
	ctx, cancel := context.WithTimeout(h.ctx, 100*time.Millisecond)
	defer cancel()
	ended, err := h.mgr.endIdleAgents(ctx, h.mgr.agents.neighbours(record))
	require.NoError(t, err)
	assert.False(t, ended)
	entry, err := h.mgr.startTreeAgent(h.ctx, record)
	require.NoError(t, err)
	assert.Same(t, previous, entry)
	_, err = h.mgr.startRunAgent(ctx, record, nil)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func observeNeighbourExit(h *harness, previous, other *treeAgent) {
	h.agentConnections.mu.Lock()
	h.agentConnections.observe = func(agent.Server, string) {
		select {
		case <-previous.process.Done():
		default:
			h.t.Error("replacement started before its predecessor left")
		}
		select {
		case <-other.gone:
		default:
			h.t.Error("replacement started before its idle neighbour left")
		}
	}
	h.agentConnections.mu.Unlock()
}
