package daemon

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AStopDuringARecoveryAttemptReportsNothing(t *testing.T) {
	for _, command := range []string{"/stop", "/kill"} {
		t.Run(command, func(t *testing.T) {
			s := newRecoveryScenario(t, trivialRespond)
			s.gate.finish = make(chan struct{})
			t.Cleanup(func() { closeOnce(s.gate.finish) })
			watcher := modeRoot(t, s.harness)
			_, _, err := (orchestratorHost{s: s.mgr}).Subscribe(s.ctx, watcher, s.root)
			require.NoError(t, err)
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
			assert.Zero(t, signalRows(t, s.harness, watcher, s.root))
			assert.Zero(t, recoveryIdleEvents(s.collector, s.root))
			closeOnce(s.gate.finish)
			waitForScenarioSignal(t, ended, "ending joins recovery's agent")
			require.NoError(t, <-endingErr)
			s.collector.waitState(s.root, controllerapi.StateIdle)
			s.waitProcess(s.process.ID, sessionwire.ProcessStateCancelled)
			assert.False(t, s.mgr.processRecoveryPending(s.root))
			assert.Zero(t, recoveryErrorCount(s.collector, s.root))
			assert.Equal(t, 1, recoveryIdleEvents(s.collector, s.root))
			s.waitUntil(
				"ending outcome reaches watcher",
				func() bool { return signalRows(t, s.harness, watcher, s.root) == 1 },
			)
			var signal string
			require.NoError(t, s.db.QueryRowContext(s.ctx, `SELECT raw_content FROM session_inbox
				WHERE session_id = ? AND json_extract(attributes, '$.signal_target_id') = ?`, watcher, s.root).Scan(&signal))
			assert.NotContains(t, signal, "stopped on an error")
			assert.True(t, strings.Contains(signal, "was stopped") || strings.Contains(signal, "was killed"))
			if command == "/stop" {
				s.reply(s.root, "input after ending", "done")
				assert.True(t, hasUserContaining(s.messages(s.root), "input after ending"))
			} else {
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
