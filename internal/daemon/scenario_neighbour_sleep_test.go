package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llm/llmtest"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/tool"
)

func TestScenario_AReplacedFolderEndsASleepingNeighbour(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: sleepingNeighbourReply})
	root := h.ask("warm the target", "done")
	neighbour := h.send("sleep as neighbour", nil)
	h.waitUntil("neighbour suspended in a durable sleep", func() bool {
		sleeps, err := h.mgr.schedules.PendingSleeps(h.ctx, neighbour)
		return err == nil && len(sleeps) == 1 && !h.mgr.HasActiveLoop(neighbour)
	})
	previous := h.treeAgent(neighbour)
	require.NotNil(t, previous)
	replaceScenarioFolder(t, h)
	require.NoError(t, os.WriteFile(filepath.Join(h.workDir(), "marker"), []byte("fresh folder"), 0o600))
	started := observeScenarioLaunch(h, previous)
	h.reply(root, "read replacement", "fresh folder")
	select {
	case <-started:
	default:
		t.Error("sleeping neighbour kept the activating tree in the old box")
	}
	wakeNeighbour(t, h, neighbour)
	h.waitAnswer(neighbour, "woke safely")
	messages := h.messages(neighbour)
	assert.Equal(t, 1, countAssistantToolCallsFor(messages, tool.IDSleep))
	assert.Equal(t, 1, countToolResultsFor(messages, tool.IDSleep))
	assert.Contains(t, lastToolResultContent(messages, tool.IDSleep), "Sleep completed")
	require.NoError(t, llmtest.ValidateToolPairing(messages))
	assert.Empty(t, lossErrorRows(h, root))
	assert.Empty(t, lossErrorRows(h, neighbour))
}

func sleepingNeighbourReply(_ string, messages []llmwire.Message) *llmwire.Response {
	if hasUserContaining(messages, "sleep as neighbour") {
		if hasToolResultFor(messages, tool.IDSleep) {
			return textReply("woke safely")
		}
		return callReply("neighbour-sleep", tool.IDSleep, `{"duration":"1h"}`)
	}
	if hasUserContaining(messages, "read replacement") {
		if result := toolResultForCallID(messages, "replacement-marker"); result != nil {
			if strings.Contains(result.Content, "fresh folder") {
				return textReply("fresh folder")
			}
			return textReply("wrong folder")
		}
		return callReply("replacement-marker", "read", `{"file_path":"marker"}`)
	}
	return textReply("done")
}

func wakeNeighbour(t *testing.T, h *harness, root int64) {
	t.Helper()
	_, err := h.db.ExecContext(h.ctx, "UPDATE schedules SET one_shot_at = ? WHERE session_id = ?",
		time.Now().Add(-time.Second).UTC(), root)
	require.NoError(t, err)
	executor := schedule.NewExecutor(h.schedules, h.mgr)
	executor.Start(h.ctx)
	t.Cleanup(executor.Stop)
}
