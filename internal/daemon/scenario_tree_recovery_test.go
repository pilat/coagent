//go:build linux

package daemon

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_ATreeWithoutSandboxFactsStaysUnrecoveredAtBoot(t *testing.T) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap is not installed")
	}

	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/false")
	blockedDir := filepath.Join(t.TempDir(), "blocked-project")
	require.NoError(t, os.Mkdir(blockedDir, 0o700))

	var blockedCalls atomic.Int64

	options := harnessOptions{
		dbPath: filepath.Join(t.TempDir(), "tree-facts-recovery.db"),
		respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
			if hasUserContaining(messages, "final_output_preview:\nhealthy output") {
				return textReply("healthy tree recovered at boot")
			}

			blockedCalls.Add(1)

			return textReply("blocked tree ran")
		},
		configure: func(cfg *config.Config) {
			cfg.WorkDir = blockedDir
			cfg.UnifiedConfig = &config.UnifiedConfig{
				Sandbox: config.SandboxConfig{Enabled: true},
			}
		},
	}
	first := newHarness(t, options)
	blockedRoot := first.createRoot(nil)
	healthyProject := testProject(t, first.store, t.TempDir())
	healthyRoot := sessionstoretest.BareRoot(t, first.db, healthyProject, "fake-model", "", nil)
	blocked := plantRecoveryProcess(t, first, blockedRoot, "blocked output", false)
	healthy := plantRecoveryProcess(t, first, healthyRoot, "healthy output", false)
	first.shutdown()
	require.NoError(t, os.Rename(blockedDir, filepath.Join(t.TempDir(), "displaced-project")))
	require.NoError(t, os.Symlink(blockedDir, blockedDir))

	second := newHarness(t, options)
	collector := second.collect()
	require.NoError(t, second.mgr.Start(second.ctx))
	collector.waitIdleAfter(healthyRoot, "healthy tree recovered at boot")
	second.waitProcess(healthy.ID, sessionwire.ProcessStateInterrupted)
	assertRecoveryInputs(t, second, healthy.ID, 1)
	assert.False(t, second.mgr.processRecoveryPending(healthyRoot))
	assert.True(t, second.mgr.processRecoveryPending(blockedRoot))
	assert.Nil(t, second.treeAgent(blockedRoot))
	assert.False(t, second.mgr.HasActiveLoop(blockedRoot))
	assert.Zero(t, blockedCalls.Load())
	assert.Empty(t, second.outbox(blockedRoot))
	assertRecoveryInputs(t, second, blocked.ID, 0)
	second.waitProcess(blocked.ID, sessionwire.ProcessStateRunning)

	for range 2 {
		sendRecoveryInput(t, second, blockedRoot, "keep this pending")
	}

	collector.waitFor(
		t,
		"two failed recovery attempts",
		func(events []controllerapi.SessionNotification) bool {
			idles := 0
			for _, event := range events {
				if event.SessionID == blockedRoot &&
					event.Notification.Type == sessionevent.NotifyStateChanged &&
					event.Notification.Status == controllerapi.StateIdle {
					idles++
				}
			}

			return idles >= 2
		},
	)

	rows := second.outbox(blockedRoot)
	require.Len(t, rows, 1)
	assert.Contains(t, rows[0].Content, "assemble session: select project sandbox rules: resolve path ")
	assert.Contains(t, rows[0].Content, blockedDir)
	assert.Contains(t, rows[0].Content, "The session is still alive — send a message to retry.")
	pending, err := second.store.ListPending(second.ctx, blockedRoot)
	require.NoError(t, err)
	require.Len(t, pending, 2)

	for _, input := range pending {
		assert.Equal(t, sessionwire.InputSourceUser, input.Source)
		assert.Equal(t, "keep this pending", input.RawContent)
	}

	assert.True(t, second.mgr.processRecoveryPending(blockedRoot))
	assert.Nil(t, second.treeAgent(blockedRoot))
	assert.False(t, second.mgr.HasActiveLoop(blockedRoot))
	assert.Zero(t, blockedCalls.Load())
	assertRecoveryInputs(t, second, blocked.ID, 0)
	second.waitProcess(blocked.ID, sessionwire.ProcessStateRunning)

	// Shutdown joins every publisher; the sentinel drains their queued notifications.
	second.shutdown()
	sentinel := sessionevent.Notification{
		Type:    sessionevent.NotifyMessage,
		Message: "recovery workers joined",
	}
	second.mgr.bus.Publish(blockedRoot, true, sentinel)
	collector.waitMessage(blockedRoot, sentinel.Message)
	assert.Equal(
		t,
		[]string{rows[0].Content, sentinel.Message},
		visibleEventMessages(collector.snapshot(), blockedRoot),
	)
}
