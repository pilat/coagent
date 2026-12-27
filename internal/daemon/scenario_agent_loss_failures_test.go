package daemon

import (
	"os"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	coagentv1 "github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/localapi"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AFailedSweepIsReported(t *testing.T) {
	for _, failure := range []string{"replacement launch", "process group confirmation"} {
		t.Run(failure, func(t *testing.T) {
			s := newAgentLossFixture(t)
			process := lossRecoveryProcess(t, s)
			var launch *failedLaunchEnvironment
			cause := "open guard:"
			if failure == "replacement launch" {
				cause = "start the session's agent: recovery launch refused"
				launch = installFailedLaunch(t, s.harness, s.root, "recovery launch refused")
				closeOnce(launch.done)
			} else {
				require.NoError(t, os.Mkdir(process.OutputPath+".guard", 0o700))
			}
			s.loseAgent(s.root)
			s.waitUntil("the failed sweep reports its cause once", func() bool {
				return len(lossErrorRows(s.harness, s.root)) == 1 && !s.mgr.HasActiveLoop(s.root)
			})
			rows := lossErrorRows(s.harness, s.root)
			assert.Contains(t, rows[0], cause)
			assert.Contains(t, rows[0], "confirm old process groups:")
			assert.True(t, s.mgr.processRecoveryPending(s.root))
			assertLossInputRecoverable(t, s.harness, s.root)
			s.waitProcess(process.ID, sessionwire.ProcessStateRunning)
			if launch != nil {
				launch.failing.Store(false)
			} else {
				require.NoError(t, os.Rename(process.OutputPath+".guard", process.OutputPath+".guard.saved"))
			}
			closeOnce(s.release)
			s.reply(s.root, "retry after recovery failed", "resumed after agent loss")
			s.waitProcess(process.ID, sessionwire.ProcessStateInterrupted)
			assert.Len(t, lossErrorRows(s.harness, s.root), 1)
			assertRecoveryInputs(t, s.harness, process.ID, 1)
		})
	}
}

func TestScenario_ALostReplacementIsNotReported(t *testing.T) {
	s := newAgentLossFixture(t)
	process := lossRecoveryProcess(t, s)
	gate := &recoveryAnswerGate{
		requests:  make(map[uint64]bool),
		skipped:   true,
		entered:   make(chan struct{}, 16),
		release:   make(chan struct{}),
		cancelled: make(chan struct{}),
	}
	t.Cleanup(func() { closeOnce(gate.release) })
	s.decorateAgent = func(server agent.Server) agent.Server {
		return &recoveryGateAgent{
			Server: server,
			gate:   gate,
		}
	}
	s.loseAgent(s.root)
	waitForScenarioSignal(t, gate.entered, "replacement's process confirmation answer")
	s.loseAgent(s.root)
	closeOnce(gate.release)
	closeOnce(s.release)
	s.waitAnswer(s.root, "resumed after agent loss")
	s.waitProcess(process.ID, sessionwire.ProcessStateInterrupted)
	assert.Equal(t, int32(3), s.starts.Load())
	assert.Empty(t, lossErrorRows(s.harness, s.root))
	assert.Zero(t, recoveryErrorCount(s.collector, s.root))
	assertRecoveryInputs(t, s.harness, process.ID, 1)
}

func TestScenario_AnAgentThatCannotStartIsReportedOnce(t *testing.T) {
	for _, timing := range []string{"before activation", "after activation"} {
		t.Run(timing, func(t *testing.T) {
			h := operatorReadHarness(t, harnessOptions{})
			root := h.createRoot(nil)
			controllers := newTestController(h.mgr)
			launch := installFailedLaunch(t, h, root, "agent launch refused")
			if timing == "before activation" {
				h.mgr.store = &failedLaunchOpeningStore{
					Store:       h.mgr.store,
					environment: launch,
				}
				closeOnce(launch.done)
			}
			h.say(root, "keep the failed start's input")
			if timing == "after activation" {
				receiveRetirementValue(t, launch.started)
				unlock, err := h.mgr.lockSessionTree(h.ctx, root)
				require.NoError(t, err)
				unlock()
				closeOnce(launch.done)
			}
			h.waitUntil("the failed start reports once", func() bool {
				return len(lossErrorRows(h, root)) == 1 && !h.mgr.HasActiveLoop(root)
			})
			want := "⚠️ Session error: start the session's agent: agent launch refused\n\n" +
				"The session is still alive — send a message to retry."
			assert.Equal(t, []string{want}, lossErrorRows(h, root))
			pending, err := h.store.ListPending(h.ctx, root)
			require.NoError(t, err)
			require.Len(t, pending, 1)
			assert.Equal(t, "keep the failed start's input", pending[0].RawContent)
			assertFailedLaunchFileRead(t, h, root, controllers)
			launch.failing.Store(false)
			h.reply(root, "retry the failed start", "done")
			assert.True(t, hasUserContaining(h.messages(root), "keep the failed start's input"))
			assert.Len(t, lossErrorRows(h, root), 1)
			assert.Equal(t, 1, h.countOutbox(root, func(text string) bool { return text == "done" }))
			pending, err = h.store.ListPending(h.ctx, root)
			require.NoError(t, err)
			assert.Empty(t, pending)
		})
	}
}

func assertFailedLaunchFileRead(
	t *testing.T,
	h *harness,
	root int64,
	controllers controllerapi.ManagerControllerFactory,
) {
	t.Helper()
	fixture := seedOperatorReads(t, h, root)
	transport, err := localapi.NewInProcess(t.Context(), controllers).Transport("failed-launch-reader")
	require.NoError(t, err)
	outputs := coagentv1connect.NewOutputServiceClient(connect.NewClient(transport))
	assertReadStartRefusal(t, "start the session's agent: agent launch refused", func() error {
		_, err := outputs.GetOutputFile(t.Context(), &coagentv1.GetOutputFileRequest{
			SessionId: root,
			OutputId:  fixture.outputID,
			MaxBytes:  100,
		})
		return err
	})
	assert.Len(t, lossErrorRows(h, root), 1)
}
