package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	coagentv1 "github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/humanize"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// The manager and daemon must agree on the durable input and the bytes it names.
func TestHarnessScenario_AttachmentBecomesDurableSyntheticMessage(t *testing.T) {
	h := newDelayedTelegramHarness(t)
	sessionID := h.produceBeforeManager(t)

	// Let the harness's own prompt turn finish before the upload arrives, so
	// the durable inbox holds at most that one consumed input.
	require.Eventually(t, func() bool {
		rec, err := h.sessions.GetSession(context.Background(), sessionID)
		return err == nil && rec.Status == sessionwire.SessionStatusCompleted
	}, 10*time.Second, 20*time.Millisecond)

	payload := []byte("%PDF-1.4 body")
	api := &fakeAttachmentAPI{getFilePath: "documents/report_1.pdf", payload: payload}
	manager, err := New(config.ManagerEntry{
		ID: delayedTelegramManagerID, BotToken: "test-token", AllowedUserIDs: []int64{harnessChatID},
	}, &config.UnifiedConfig{}, h.transport)
	require.NoError(t, err)
	client := &http.Client{Transport: roundTripFunc(api.RoundTrip)}
	manager.httpClient = client
	manager.fileClient = client

	msg := &telegramMessage{
		Caption: "quarterly numbers",
		Document: &telegramDocument{
			FileID: "doc-77", FileName: "report.pdf", MimeType: "application/pdf",
		},
	}

	manager.handleAttachment(context.Background(), msg, attachmentOf(msg), sessionID)

	// The pre-manager harness queued its own initial-prompt input first; skip
	// any pending inputs until the synthetic message surfaces.
	var stored string
	require.Eventually(t, func() bool {
		input, peekErr := h.sessions.PeekPending(context.Background(), sessionID)
		if peekErr != nil || !strings.Contains(input.RawContent, "The user attached a file:") {
			return false
		}

		stored = input.RawContent

		return true
	}, 10*time.Second, 20*time.Millisecond)

	wantPrefix := "quarterly numbers\n\nThe user attached a file:\n" +
		"- name: report.pdf\n" +
		fmt.Sprintf("- size: %s\n", payloadSizeText(payload)) +
		"- path: "
	assert.True(t, strings.HasPrefix(stored, wantPrefix),
		"exact metadata template, got:\n%s", stored)

	savedPath := extractedPath(stored)
	record, err := h.sessions.GetSession(t.Context(), sessionID)
	require.NoError(t, err)
	projectDir, err := coagenthome.ProcessProjectDir(record.ProjectID)
	require.NoError(t, err)
	assert.True(
		t,
		strings.HasPrefix(
			savedPath,
			filepath.Join(projectDir, "input-files", fmt.Sprint(sessionID))+string(filepath.Separator),
		),
		"file beneath the session's project directory, got %s",
		savedPath,
	)
	assert.True(t, strings.HasSuffix(savedPath, "/report.pdf"), "the uploaded name is kept")

	savedFile := extractedPath(stored)
	data, err := os.ReadFile(savedFile)
	require.NoError(t, err)
	assert.Equal(t, payload, data, "the saved file is byte-identical to the upload")

	assert.NotContains(t, stored, "Use the read tool", "a pdf gets no image advice")
}

func TestHarnessScenario_AttachmentNamesAnUntitledSession(t *testing.T) {
	for _, caption := range []string{"quarterly numbers\nplease review", ""} {
		t.Run(caption, func(t *testing.T) {
			h := newDelayedTelegramHarness(t)
			id, err := h.controller.CreateSession(t.Context(), controllerapi.SessionCreateData{
				WorkDir: h.workDir, Model: "fake-model",
			})
			require.NoError(t, err)
			api := &fakeAttachmentAPI{getFilePath: "documents/report.pdf", payload: []byte("%PDF-1.4 body")}
			manager, err := New(config.ManagerEntry{
				ID: delayedTelegramManagerID, BotToken: "test-token", AllowedUserIDs: []int64{harnessChatID},
			}, &config.UnifiedConfig{}, h.transport)
			require.NoError(t, err)
			client := &http.Client{Transport: roundTripFunc(api.RoundTrip)}
			manager.httpClient = client
			manager.fileClient = client
			msg := &telegramMessage{
				Caption:  caption,
				Document: &telegramDocument{FileID: "doc-77", FileName: "report.pdf"},
			}
			manager.handleAttachment(t.Context(), msg, attachmentOf(msg), id)
			record, err := h.sessions.GetSession(t.Context(), id)
			require.NoError(t, err)
			want := "quarterly numbers"
			if caption == "" {
				want = "report.pdf"
			}
			assert.Equal(t, want, record.Attributes["title"])
		})
	}
}

func TestHarnessScenario_InputFileIsTheSameFromEveryClient(t *testing.T) {
	h := newDelayedTelegramHarness(t)
	id, err := h.controller.CreateSession(t.Context(), controllerapi.SessionCreateData{
		WorkDir: h.workDir, Model: "fake-model",
	})
	require.NoError(t, err)
	payload := []byte("%PDF-1.4 body")
	api := &fakeAttachmentAPI{getFilePath: "documents/report.pdf", payload: payload}
	manager, err := New(config.ManagerEntry{
		ID: delayedTelegramManagerID, BotToken: "test-token", AllowedUserIDs: []int64{harnessChatID},
	}, &config.UnifiedConfig{}, h.transport)
	require.NoError(t, err)
	client := &http.Client{Transport: roundTripFunc(api.RoundTrip)}
	manager.httpClient = client
	manager.fileClient = client
	msg := &telegramMessage{
		Caption:  "quarterly numbers",
		Document: &telegramDocument{FileID: "doc-77", FileName: "report.pdf"},
	}
	manager.handleAttachment(t.Context(), msg, attachmentOf(msg), id)

	other := newAPI(h.transport)
	upload, err := other.sessions.UploadFile(t.Context(), &coagentv1.UploadFileRequest{
		SessionId: id, Name: "report.pdf", Content: payload,
	})
	require.NoError(t, err)
	_, err = other.sessions.SendInput(t.Context(), &coagentv1.SendInputRequest{
		SessionId: id, Text: msg.Caption, FilePaths: []string{upload.GetPath()}, IdempotencyKey: "other-client-file",
	})
	require.NoError(t, err)
	rows, err := h.db.QueryContext(
		t.Context(),
		`SELECT raw_content, attributes FROM session_inbox WHERE session_id = ? ORDER BY id`,
		id,
	)
	require.NoError(t, err)
	defer rows.Close()
	var contents []string
	var files []any
	for rows.Next() {
		var raw, encoded string
		require.NoError(t, rows.Scan(&raw, &encoded))
		var attrs map[string]any
		require.NoError(t, json.Unmarshal([]byte(encoded), &attrs))
		assert.Equal(t, msg.Caption, attrs[sessionstore.InputAttributeText])
		path := extractedPath(raw)
		require.NotEmpty(t, path)
		assert.Equal(
			t,
			[]any{map[string]any{"path": path, "size": float64(len(payload))}},
			attrs[sessionstore.InputAttributeFiles],
		)
		normalized := filepath.Join(filepath.Dir(filepath.Dir(path)), "random", filepath.Base(path))
		contents = append(contents, strings.ReplaceAll(raw, path, normalized))
		fileJSON, err := json.Marshal(attrs[sessionstore.InputAttributeFiles])
		require.NoError(t, err)
		var normalizedFiles any
		require.NoError(
			t,
			json.Unmarshal([]byte(strings.ReplaceAll(string(fileJSON), path, normalized)), &normalizedFiles),
		)
		files = append(files, normalizedFiles)
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, payload, data)
	}
	require.NoError(t, rows.Err())
	require.Len(t, contents, 2)
	assert.Equal(t, contents[0], contents[1])
	assert.Equal(t, files[0], files[1])
}

func payloadSizeText(payload []byte) string {
	return humanize.FormatSize(int64(len(payload)))
}
