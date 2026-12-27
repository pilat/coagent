package telegram

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
)

func TestHarnessScenario_ALargeAttachmentArrivesWhole(t *testing.T) {
	h := newDelayedTelegramHarness(t)
	id, err := h.controller.CreateSession(t.Context(), controllerapi.SessionCreateData{
		WorkDir: h.workDir,
		Model:   "fake-model",
	})
	require.NoError(t, err)
	payload := bytes.Repeat([]byte("large attachment\n"), (20<<20)/17+1)[:20<<20]
	api := &fakeAttachmentAPI{
		getFilePath: "documents/report.txt",
		payload:     payload,
	}
	manager, err := New(config.ManagerEntry{
		ID:             delayedTelegramManagerID,
		BotToken:       "test-token",
		AllowedUserIDs: []int64{harnessChatID},
	}, &config.UnifiedConfig{}, h.transport)
	require.NoError(t, err)
	client := &http.Client{Transport: roundTripFunc(api.RoundTrip)}
	manager.httpClient = client
	manager.fileClient = client
	message := &telegramMessage{
		Caption: "inspect the whole attachment",
		Document: &telegramDocument{
			FileID:   "large-document",
			FileName: "report.txt",
		},
	}
	manager.handleAttachment(t.Context(), message, attachmentOf(message), id)
	input, err := h.sessions.PeekPending(t.Context(), id)
	require.NoError(t, err)
	path := extractedPath(input.RawContent)
	require.NotEmpty(t, path)
	assert.Equal(t, message.Caption, input.Attributes[sessionstore.InputAttributeText])
	assert.Equal(t, []any{map[string]any{
		"path": path,
		"size": float64(len(payload)),
	}}, input.Attributes[sessionstore.InputAttributeFiles])
	assert.Equal(t, message.Caption+"\n\nThe user attached a file:\n"+
		"- name: report.txt\n"+
		fmt.Sprintf("- size: %s\n", payloadSizeText(payload))+
		"- path: "+path, strings.TrimSuffix(input.RawContent, "\n"))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, payload, got)
	assert.Equal(t, []string{fmt.Sprintf("📎 report.txt (%s) → %s", payloadSizeText(payload), path)}, api.sentMessages)
}
