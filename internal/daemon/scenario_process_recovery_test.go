package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_UnconfirmedProcessGroupStaysInsideItsTree(t *testing.T) {
	for _, ending := range []string{"recover", "kill", "stop"} {
		t.Run(ending, func(t *testing.T) {
			var callsA atomic.Int64
			respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
				if hasUserContaining(messages, "tree A after stop") {
					callsA.Add(1)
					return textReply("tree A stopped then resumed")
				}
				if hasUserContaining(messages, "tree A") {
					callsA.Add(1)
					assert.True(t, hasUserContaining(messages, "final_output_preview:\ntree A output"))
					return textReply("tree A recovered")
				}
				assert.True(t, hasUserContaining(messages, "final_output_preview:\ntree B output"))
				return textReply("tree B recovered")
			}
			dbPath := filepath.Join(t.TempDir(), "recovery.db")
			first := newHarness(t, harnessOptions{dbPath: dbPath, respond: respond})
			rootA := first.createRoot(nil)
			rootB := first.createRoot(nil)
			processA := plantRecoveryProcess(t, first, rootA, "tree A output", false)
			processB := plantRecoveryProcess(t, first, rootB, "tree B output", false)
			require.NoError(t, os.Mkdir(processA.OutputPath+".guard", 0o700))
			second := newHarness(t, harnessOptions{dbPath: dbPath, respond: respond})
			collector := second.collect()
			require.NoError(t, second.mgr.Start(second.ctx))
			collector.waitIdleAfter(rootB, "tree B recovered")
			second.waitProcess(processB.ID, sessionwire.ProcessStateInterrupted)
			assertRecoveryInputs(t, second, processB.ID, 1)
			second.waitProcess(processA.ID, sessionwire.ProcessStateRunning)
			assertRecoveryInputs(t, second, processA.ID, 0)
			assert.Zero(t, callsA.Load())
			second.say(rootA, "tree A blocked input")
			second.waitUntil("one recovery error", func() bool {
				return recoveryErrorCount(collector, rootA) == 1
			})
			second.waitAnswer(rootA, "")
			assert.Equal(t, 1, recoveryErrorCount(collector, rootA))
			assert.Zero(t, callsA.Load())
			assertRecoveryInputs(t, second, processA.ID, 0)
			if ending == "kill" {
				second.say(rootA, "/kill")
				final := second.waitProcess(processA.ID, sessionwire.ProcessStateCancelled)
				assert.Equal(t, sessionwire.ProcessIntentSessionKilled, final.HostIntent)
				assertRecoveryInputs(t, second, processA.ID, 0)
				assert.Zero(t, callsA.Load())
				return
			}
			if ending == "stop" {
				second.say(rootA, "/stop")
				final := second.waitProcess(processA.ID, sessionwire.ProcessStateCancelled)
				assert.Equal(t, sessionwire.ProcessIntentSessionStopped, final.HostIntent)
				assertRecoveryInputs(t, second, processA.ID, 0)
				assert.Zero(t, callsA.Load())
				_, pending := second.mgr.unrecovered.Load(rootA)
				assert.False(t, pending)
				guard, err := os.Stat(processA.OutputPath + ".guard")
				require.NoError(t, err)
				assert.True(t, guard.IsDir())
				second.reply(rootA, "tree A after stop", "tree A stopped then resumed")
				assertRecoveryInputs(t, second, processA.ID, 0)
				return
			}
			require.NoError(t, os.Rename(processA.OutputPath+".guard", processA.OutputPath+".guard.saved"))
			second.say(rootA, "tree A retry")
			collector.waitIdleAfter(rootA, "tree A recovered")
			second.waitProcess(processA.ID, sessionwire.ProcessStateInterrupted)
			assertRecoveryInputs(t, second, processA.ID, 1)
			assert.Positive(t, callsA.Load())
		})
	}
}

func TestScenario_MissingProcessDirectoryCountsAsGone(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "missing-directory.db")
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		assert.True(t, hasUserContaining(messages, "preview_status: binary_omitted"))
		return textReply("missing output recovered")
	}
	first := newHarness(t, harnessOptions{dbPath: dbPath, respond: respond})
	root := first.createRoot(nil)
	process := plantRecoveryProcess(t, first, root, "missing output", true)
	second := newHarness(t, harnessOptions{dbPath: dbPath, respond: respond})
	collector := second.collect()
	require.NoError(t, second.mgr.Start(second.ctx))
	collector.waitIdleAfter(root, "missing output recovered")
	second.waitProcess(process.ID, sessionwire.ProcessStateInterrupted)
	assertRecoveryInputs(t, second, process.ID, 1)
}

func plantRecoveryProcess(t *testing.T, h *harness, root int64, output string, missing bool) sessionwire.Process {
	t.Helper()
	require.NoError(t, h.store.UpdateSessionStatus(h.ctx, root, sessionwire.SessionStatusCompleted))
	path := filepath.Join(t.TempDir(), "process.output")
	if missing {
		path = filepath.Join(path, "absent", "process.output")
	} else {
		require.NoError(t, os.WriteFile(path, []byte(output+"\n"), 0o600))
	}
	now := time.Now().UTC()
	process := sessionwire.Process{
		ID:            "recovery-" + output,
		SessionID:     root,
		RootSessionID: root,
		ToolCallID:    "recovery-call",
		OutputPath:    path,
		CreatedAt:     now,
		Deadline:      now.Add(time.Minute),
		AdvertisedAt:  &now,
		OutputSize:    int64(len(output) + 1),
		State:         sessionwire.ProcessStateRunning,
	}
	require.NoError(t, h.mgr.processStore.InsertProcess(h.ctx, process))
	return process
}

func assertRecoveryInputs(t *testing.T, h *harness, processID string, want int) {
	t.Helper()
	var count int
	require.NoError(t, h.db.QueryRowContext(h.ctx, `SELECT COUNT(*) FROM session_inbox
		WHERE source = 'process' AND json_extract(attributes, '$.process_id') = ?`, processID).Scan(&count))
	assert.Equal(t, want, count)
}

func recoveryErrorCount(collector *eventCollector, root int64) int {
	count := 0
	for _, event := range collector.snapshot() {
		if event.SessionID == root && event.Notification.Type == sessionevent.NotifyMessage &&
			strings.HasPrefix(event.Notification.Message, "⚠️ Session error:") {
			count++
		}
	}
	return count
}
