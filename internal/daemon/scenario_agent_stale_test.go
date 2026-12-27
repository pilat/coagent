package daemon

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

type staleTestAgent struct {
	environment.Agent
}

type concurrentStaleAgent struct {
	environment.Agent
	entered chan<- struct{}
	release <-chan struct{}
}

func (*staleTestAgent) Stale() bool { return true }

func (a *concurrentStaleAgent) Stale() bool {
	a.entered <- struct{}{}
	<-a.release
	return true
}

func TestScenario_AReplacedFolderEndsIdleNeighbours(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.ask("warm the first tree", "done")
	neighbour := h.ask("warm the other tree", "done")
	previous := h.treeAgent(root)
	other := h.treeAgent(neighbour)
	require.NotNil(t, previous)
	require.NotNil(t, other)
	h.waitUntil("both agents retain their processes", func() bool {
		h.mgr.agents.mu.Lock()
		defer h.mgr.agents.mu.Unlock()
		return previous.process != nil && other.process != nil
	})
	h.mgr.agents.mu.Lock()
	previous.process = &staleTestAgent{Agent: previous.process}
	h.mgr.agents.mu.Unlock()
	observeNeighbourExit(h, previous, other)
	h.reply(root, "run with fresh mounts", "done")
	select {
	case <-other.gone:
	default:
		t.Fatal("the idle neighbour still holds the replaced folder mounted")
	}
	assert.NotEqual(t, previous.token, h.treeAgent(root).token)
	assert.Empty(t, lossErrorRows(h, root))
}

func TestScenario_AStaleAgentIsReplacedBeforeTheNextRun(t *testing.T) {
	for _, activity := range []string{"idle", "read", "process", "subagent", "recovery"} {
		t.Run(activity, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			root := h.ask("warm the first agent", "done")
			previous := h.treeAgent(root)
			require.NotNil(t, previous)
			h.waitUntil("the supervisor retains its process", func() bool {
				h.mgr.agents.mu.Lock()
				defer h.mgr.agents.mu.Unlock()
				return previous.process != nil
			})
			h.mgr.agents.mu.Lock()
			previous.process = &staleTestAgent{Agent: previous.process}
			h.mgr.agents.mu.Unlock()
			release := holdStaleActivity(t, h, root, previous, activity)
			var overlap bool
			h.agentConnections.mu.Lock()
			h.agentConnections.observe = func(agent.Server, string) {
				select {
				case <-previous.process.Done():
				default:
					overlap = true
				}
			}
			h.agentConnections.mu.Unlock()
			if activity != "idle" {
				unlock, err := h.mgr.lockSessionTree(h.ctx, root)
				require.NoError(t, err)
				entry, err := h.mgr.startRunAgent(h.ctx, h.session(root), nil)
				unlock()
				require.NoError(t, err)
				assert.Same(t, previous, entry)
			}
			release()
			h.reply(root, "run with fresh mounts", "done")
			next := h.treeAgent(root)
			require.NotNil(t, next)
			assert.NotEqual(t, previous.token, next.token)
			assert.False(t, overlap, "the next agent must wait for its predecessor")
			assert.Empty(t, lossErrorRows(h, root))
		})
	}
}

func holdStaleActivity(t *testing.T, h *harness, root int64, entry *treeAgent, activity string) func() {
	t.Helper()
	var release func()
	switch activity {
	case "read":
		release = h.mgr.agents.reading(entry)
	case "process":
		process := seedIdleProcess(t, h, root, false)
		release = func() {
			exitCode := 0
			_, _, err := h.mgr.processStore.Finalize(h.ctx, process.ID,
				sessionwire.ProcessEnd{State: sessionwire.ProcessStateCompleted, ExitCode: &exitCode})
			assert.NoError(t, err)
		}
	case "recovery":
		h.mgr.unrecovered.Store(root, true)
		release = func() { h.mgr.unrecovered.Delete(root) }
	case "subagent":
		child := createBackgroundChild(t, h.mgr, h.projectID, root)
		_, cancel := context.WithCancel(h.ctx)
		rs := newRunner(
			cancel,
			h.workDir(),
			h.session(child),
			waitingRunner{sessionID: child, child: true, parentID: root},
			false,
		)
		require.True(t, h.mgr.runners.tryAdmit(true, root))
		_, registered := h.mgr.runners.register(rs)
		require.True(t, registered)
		release = func() {
			cancel()
			h.mgr.releaseRunner(rs)
		}
	default:
		release = func() {}
	}
	release = sync.OnceFunc(release)
	t.Cleanup(release)
	return release
}
