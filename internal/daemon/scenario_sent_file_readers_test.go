package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionevent"
)

func TestHarnessScenario_SentFileIsANoticeUntilTheAnswer(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if !hasUserContaining(messages, "SEND_FILE_READERS") {
			return textReply("No file requested.")
		}

		if toolResultForCallID(messages, "send-report") != nil {
			once.Do(func() { close(entered) })
			<-release

			return textReply("Report ready.")
		}

		return callReply("send-report", "send_file", `{"file_path":"report.txt"}`)
	}})
	t.Cleanup(func() { closeOnce(release) })
	collector := h.collect()
	root := h.createRoot(nil)
	require.NoError(t, os.WriteFile(filepath.Join(h.workDir(), "report.txt"), []byte("the report"), 0o600))
	h.say(root, "SEND_FILE_READERS")
	waitForScenarioSignal(t, entered, "provider after the file commit")
	assertAppTurnOver(t, h, root, root, false)
	control := toolCallController(t, h)
	entry, newest, err := control.ChatEntry(h.ctx, "", root, 3)
	require.NoError(t, err)
	require.Len(t, entry, 2)
	file := entry[1]
	require.NotNil(t, file.File)
	assert.Equal(t, "notice", file.Kind)
	assert.Equal(t, file.ID, newest)
	assert.True(t, strings.HasPrefix(file.Content, "📎 report.txt (10B) → "))
	assertSentFileSummary(t, h, root, "notice", "📎 report.txt (10B) → ", false)
	observed := len(collector.snapshot())
	collector.waitFor(
		t,
		"heartbeat can hint the persisted file row",
		func(events []controllerapi.SessionNotification) bool {
			for _, event := range events[observed:] {
				if event.SessionID == root && event.Notification.Type == sessionevent.NotifyHeartbeat {
					return true
				}
			}

			return false
		},
	)
	assert.Zero(t, countPublishedMessage(collector.snapshot(), root, file.Content))
	rows, err := control.ChatOutputs(h.ctx, "", root, file.ID-1, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, file, rows[0])
	closeOnce(release)
	waitSettledAnswer(t, h, root, "Report ready.")
	assertAppTurnOver(t, h, root, root, true)
	assertSentFileSummary(t, h, root, "answer", "Report ready.", true)
}

func assertSentFileSummary(t *testing.T, h *harness, root int64, kind, prefix string, over bool) {
	t.Helper()
	sessions, err := toolCallController(t, h).ChatSessions(h.ctx, "")
	require.NoError(t, err)
	for _, session := range sessions {
		if session.ID != root {
			continue
		}

		require.NotNil(t, session.Latest)
		assert.Equal(t, kind, session.Latest.Kind)
		assert.True(t, strings.HasPrefix(session.Latest.Content, prefix))
		assert.Equal(t, over, session.TurnOver)

		return
	}

	t.Fatalf("session #%d is missing from the list", root)
}
