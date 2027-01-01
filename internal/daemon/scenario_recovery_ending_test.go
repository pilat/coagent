package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AStopDuringARecoveryAttemptReportsNothing(t *testing.T) {
	for _, command := range []string{"/stop", "/kill"} {
		t.Run(command, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			pipeline := h.savePipeline(onlyAsk("block work"))
			run, err := h.mgr.StartRun(
				h.ctx,
				controllerapi.RunStart{PipelineID: pipeline.ID},
				controllerapi.StartedByOperator,
			)
			require.NoError(t, err)
			s := prepareRecoveryScenario(t, h, h.execution(run, "Ask").SessionID)
			s.gate.finish = make(chan struct{})
			t.Cleanup(func() { closeOnce(s.gate.finish) })
			require.NoError(t, h.mgr.Start(h.ctx))
			terminal := sessionstore.StopTerminalContent + "\nCancelled background processes: 1"
			if command == "/kill" {
				terminal = "Session killed. Cancelled background processes: 1"
			}
			terminalRows := func() int {
				return s.countOutbox(s.root, func(text string) bool { return text == terminal })
			}
			sendRecoveryInput(t, s.harness, s.root, "input before ending")
			waitForScenarioSignal(t, s.gate.entered, "recovery answer before ending")
			ended := make(chan struct{})
			endingErr := make(chan error, 1)
			go func() {
				endingErr <- s.mgr.sendToSession(s.ctx, s.root, command)
				close(ended)
			}()
			waitForScenarioSignal(t, s.gate.cancelled, "agent cancellation fails the pending recovery")
			s.waitAttempt(s.root)
			assert.Zero(t, recoveryErrorCount(s.collector, s.root))
			assert.Zero(t, recoveryIdleEvents(s.collector, s.root))
			assert.Equal(
				t,
				controllerapi.BlockRunning,
				h.execution(run, "Ask").State,
				"the block waits for the recovering agent",
			)
			closeOnce(s.gate.finish)
			waitForScenarioSignal(t, ended, "ending joins recovery's agent")
			require.NoError(t, <-endingErr)
			assert.Equal(t, controllerapi.RunStopped, h.runDetails(run).Run.State)
			assert.Equal(t, controllerapi.BlockStopped, h.execution(run, "Ask").State)
			s.collector.waitState(s.root, controllerapi.StateIdle)
			s.waitProcess(s.process.ID, sessionwire.ProcessStateCancelled)
			assert.False(t, s.mgr.processRecoveryPending(s.root))
			assert.Zero(t, recoveryErrorCount(s.collector, s.root))
			assert.Equal(t, 1, recoveryIdleEvents(s.collector, s.root))
			assert.Equal(t, 1, terminalRows())
			assert.Empty(t, lossErrorRows(s.harness, s.root))
			assertAppTurnOver(t, s.harness, s.root, s.root, true)
			if command == "/stop" {
				assert.Equal(t, sessionwire.SessionStatusStopped, s.session(s.root).Status)
				s.reply(s.root, "input after ending", "done")
				assert.True(t, hasUserContaining(s.messages(s.root), "input after ending"))
			} else {
				assert.NotNil(t, s.session(s.root).KilledAt)
				require.ErrorContains(t, s.mgr.sendToSession(s.ctx, s.root, "input after ending"), "killed")
			}
		})
	}
}

func recoveryIdleEvents(collector *eventCollector, sessionID int64) int {
	count := 0
	for _, event := range collector.snapshot() {
		if event.SessionID == sessionID && event.Notification.Type == sessionevent.NotifyStateChanged &&
			event.Notification.Status == controllerapi.StateIdle {
			count++
		}
	}
	return count
}
