package daemon

import (
	"testing"
	"testing/synctest"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

type unattachedRecoveryEnvironment struct {
	environment.Service
	started chan struct{}
	release chan struct{}
	done    chan struct{}
}

// StartAgent delays launch confirmation so recovery's deadline expires first.
func (e *unattachedRecoveryEnvironment) StartAgent(connect.Transport, string) environment.Agent {
	close(e.started)
	<-e.release
	return &failedLaunchAgent{done: e.done}
}

func TestScenario_ARecoveryAgentThatNeverAttachesIsReported(t *testing.T) {
	for _, path := range []string{"loss sweep", "input retry"} {
		t.Run(path, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			root := h.createRoot(nil)
			process := plantRecoveryProcess(t, h, root, "unconfirmed recovery", false)
			lifecycleInput(h.ctx, t, h.mgr, root, "keep this recovery input")
			h.agentClient(root)
			h.waitUntil("the original agent attached", func() bool {
				return h.mgr.agents.server.Attached(h.treeAgent(root).token)
			})
			gone := captureLostAgent(h, root)
			h.mgr.life.wait()
			synctest.Test(t, func(t *testing.T) {
				defer h.shutdown()
				launch := &unattachedRecoveryEnvironment{
					Service: h.mgr.agents.environments,
					started: make(chan struct{}),
					release: make(chan struct{}),
					done:    make(chan struct{}),
				}
				h.mgr.agents.environments = launch
				if path == "loss sweep" {
					h.mgr.agentLost(root, gone)
				} else {
					h.mgr.startProcessRecovery(root)
				}
				<-launch.started
				synctest.Wait()
				time.Sleep(time.Second)
				close(launch.release)
				time.Sleep(29 * time.Second)
				synctest.Wait()
				rows := lossErrorRows(h, root)
				require.Len(t, rows, 1, "an unmarked recovery deadline must be reported")
				assert.Contains(t, rows[0], "confirm old process groups: context deadline exceeded")
				assert.True(t, h.mgr.processRecoveryPending(root))
				assert.False(t, h.mgr.HasActiveLoop(root))
				assertLossInputRecoverable(t, h, root)
				h.waitProcess(process.ID, sessionwire.ProcessStateRunning)
				h.mgr.agents.mu.Lock()
				assert.Equal(t, 1, h.mgr.agents.losses[root])
				h.mgr.agents.mu.Unlock()
				time.Sleep(time.Second)
				synctest.Wait()
				assert.Nil(t, h.treeAgent(root))
				assert.Len(t, lossErrorRows(h, root), 1)
				h.mgr.agents.mu.Lock()
				assert.Equal(t, 1, h.mgr.agents.losses[root])
				h.mgr.agents.mu.Unlock()
			})
		})
	}
}
