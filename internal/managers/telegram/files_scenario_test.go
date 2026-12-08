package telegram

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llm"
	"github.com/pilat/coagent/internal/llmwire"
)

type sentFileClient struct{ delayedTelegramClient }

func (sentFileClient) Chat(
	_ context.Context, _ string, messages []llmwire.Message, _ []llmwire.ToolSchema, _ ...llmwire.ChatOption,
) (*llmwire.Response, error) {
	for _, message := range messages {
		if message.Role == llmwire.RoleTool && message.ToolName == "send_file" {
			return &llmwire.Response{Text: "delayed telegram answer", FinishType: llmwire.FinishStop}, nil
		}
	}

	return &llmwire.Response{FinishType: llmwire.FinishToolCalls, ToolCalls: []llmwire.ToolCall{
		{ID: "report", Name: "send_file", Arguments: []byte(`{"file_path":"report.txt"}`)},
	}}, nil
}

func TestHarnessScenario_SentFileArrivesOnceAcrossARestart(t *testing.T) {
	h, id, row := sentFileBacklog(t)
	first := newChatTelegramManager(t, h)
	require.NoError(t, first.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, first.Stop(context.Background())) })
	awaitChatTail(t, h, id)
	require.NoError(t, first.Stop(context.Background()))
	enqueueChatMessage(t, h, id, "next row")
	second := newChatTelegramManager(t, h)
	require.NoError(t, second.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, second.Stop(context.Background())) })
	awaitChatTail(t, h, id)
	var files []delayedTelegramCall
	for _, call := range h.recorder.snapshot() {
		if call.Method == "sendDocument" || call.Method == "sendPhoto" {
			files = append(files, call)
		}
	}

	require.Len(t, files, 1)
	assert.Equal(t, "sendDocument", files[0].Method)
	assert.Equal(t, "report.txt", files[0].FileName)
	assert.Equal(t, []byte("exact report bytes"), files[0].Content)
	assert.Equal(t, textToTelegramHTML(fmt.Sprintf("**#%d %s**", id, row.Name)), files[0].Text)
	assert.True(t, hasTelegramMessage(h.recorder.snapshot(), fmt.Sprintf("<b>#%d %s</b>\n\nnext row", id, row.Name)))
}

func TestHarnessScenario_MissingSentFileDoesNotStopTheChat(t *testing.T) {
	h, id, row := sentFileBacklog(t)
	require.NoError(t, os.Rename(row.File.Path, filepath.Join(t.TempDir(), "removed-copy")))
	m := newChatTelegramManager(t, h)
	require.NoError(t, m.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, m.Stop(context.Background())) })
	awaitChatTail(t, h, id)
	calls := h.recorder.snapshot()
	assert.True(t, hasTelegramMessage(calls, fmt.Sprintf(
		"⚠ output #%d not delivered: read output file: the sent file of output %d is no longer on disk",
		row.ID,
		row.ID,
	)))
	assert.True(t, hasTelegramMessage(calls, fmt.Sprintf("<b>#%d %s</b>\n\ndelayed telegram answer", id, row.Name)))
	for _, call := range calls {
		assert.NotContains(t, []string{"sendDocument", "sendPhoto"}, call.Method)
	}
}

func TestHarnessScenario_ChangedSentFileDoesNotStopTheChat(t *testing.T) {
	h, id, row := sentFileBacklog(t)
	require.NoError(t, os.WriteFile(row.File.Path, []byte("short"), 0o600))
	m := newChatTelegramManager(t, h)
	require.NoError(t, m.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, m.Stop(context.Background())) })
	awaitChatTail(t, h, id)
	calls := h.recorder.snapshot()
	assert.True(t, hasTelegramMessage(calls, fmt.Sprintf(
		"⚠ output #%d not delivered: read output file: the sent file of output %d has changed on disk",
		row.ID,
		row.ID,
	)))
	assert.True(t, hasTelegramMessage(calls, fmt.Sprintf("<b>#%d %s</b>\n\ndelayed telegram answer", id, row.Name)))
	for _, call := range calls {
		assert.NotContains(t, []string{"sendDocument", "sendPhoto"}, call.Method)
	}
}

func sentFileBacklog(t *testing.T) (*delayedTelegramHarness, int64, controllerapi.ChatOutput) {
	t.Helper()
	h := newDelayedTelegramHarnessWithClient(t, func(*config.Config) (llm.Client, error) {
		return sentFileClient{}, nil
	})
	require.NoError(t, os.WriteFile(filepath.Join(h.workDir, "report.txt"), []byte("exact report bytes"), 0o600))
	id := h.produceBeforeManager(t)
	h.waitForBacklog(t, id)
	require.Eventually(t, func() bool { return !h.service.HasActiveLoop(id) }, 5*time.Second, time.Millisecond)
	chat := h.controller.(controllerapi.ChatFocusController)
	key := strconv.FormatInt(harnessChatID, 10)
	require.NoError(t, chat.SetChatFocus(t.Context(), key, id))
	rows, err := chat.ChatOutputs(t.Context(), key, id, 0, 100)
	require.NoError(t, err)
	for _, row := range rows {
		if row.File != nil {
			return h, id, row
		}
	}

	t.Fatal("send_file produced no file row")

	return nil, 0, controllerapi.ChatOutput{}
}
