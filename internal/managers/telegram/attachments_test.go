package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

// fakeAttachmentAPI serves getFile, the file download endpoint and records
// every sendMessage text, all through one transport.
type fakeAttachmentAPI struct {
	getFileCalls int
	getFilePath  string
	payload      []byte
	downloadCode int // non-zero overrides 200 on the /file/ endpoint

	sentMessages []string
}

func (f *fakeAttachmentAPI) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.Contains(req.URL.Path, "/getFile") {
		f.getFileCalls++
		return telegramJSONResponse(`{"ok":true,"result":{"file_path":"` + f.getFilePath + `"}}`), nil
	}

	if strings.Contains(req.URL.Path, "/file/bot") {
		code := f.downloadCode
		if code == 0 {
			code = http.StatusOK
		}

		return &http.Response{
			StatusCode: code,
			Body:       io.NopCloser(strings.NewReader(string(f.payload))),
			Header:     make(http.Header),
			Request:    req,
		}, nil
	}

	if !strings.Contains(req.URL.Path, "/sendMessage") {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"ok":true,"result":{}}`)),
			Header:     make(http.Header),
			Request:    req,
		}, nil
	}

	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		panic(err)
	}

	f.sentMessages = append(f.sentMessages, body.Text)

	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(`{"ok":true,"result":{"message_id":7}}`)),
		Header:     make(http.Header),
		Request:    req,
	}, nil
}

func newAttachmentTestManager(t *testing.T, api *fakeAttachmentAPI, controller *fakeController) *Manager {
	t.Helper()

	client := &http.Client{Transport: roundTripFunc(api.RoundTrip)}

	return &Manager{
		id:             "telegram-main",
		cfg:            config.ManagerEntry{ID: "telegram-main", BotToken: "tok", AllowedUserIDs: []int64{1}},
		api:            servedAPI(t, controller, controller),
		httpClient:     client,
		downloadClient: client,
	}
}

func TestAttachment_DocumentSavedAndInjected(t *testing.T) {
	t.Parallel()

	api := &fakeAttachmentAPI{getFilePath: "documents/report_1.pdf", payload: []byte("%PDF-1.4 body")}
	controller := &fakeController{}
	m := newAttachmentTestManager(t, api, controller)

	msg := &telegramMessage{
		Caption: "please review",
		Document: &telegramDocument{
			FileID: "doc-1", FileName: "report.pdf", MimeType: "application/pdf",
		},
	}

	m.handleAttachment(context.Background(), msg, attachmentOf(msg), 99)

	require.Len(t, controller.messageCalls, 1)
	assert.Equal(t, "please review", controller.messageCalls[0].Message)
	assert.Equal(t, []string{"/uploaded/report.pdf"}, controller.messageCalls[0].FilePaths)
	require.Len(t, controller.uploadCalls, 1)
	assert.Equal(t, uploadCall{sessionID: 99, name: "report.pdf", content: api.payload}, controller.uploadCalls[0])

	require.NotEmpty(t, api.sentMessages)
	assert.Equal(t, "📎 report.pdf (13B) → /uploaded/report.pdf", api.sentMessages[0])
}

func extractedPath(synthetic string) string {
	const marker = "- path: "
	for line := range strings.SplitSeq(synthetic, "\n") {
		if rest, ok := strings.CutPrefix(line, marker); ok {
			return rest
		}
	}

	return ""
}

func TestAttachment_DownloadFailureRepliesWithoutInjection(t *testing.T) {
	t.Parallel()

	api := &fakeAttachmentAPI{getFilePath: "documents/x.pdf", downloadCode: http.StatusInternalServerError}
	controller := &fakeController{}
	m := newAttachmentTestManager(t, api, controller)

	msg := &telegramMessage{Document: &telegramDocument{FileID: "doc-4", FileName: "x.pdf"}}

	m.handleAttachment(context.Background(), msg, attachmentOf(msg), 99)

	assert.Empty(t, controller.messageCalls, "a failed save injects nothing")
	require.Len(t, api.sentMessages, 1)
	assert.Equal(t, "❌ Failed to save x.pdf: download attachment: download failed with status 500", api.sentMessages[0])
}

func TestAttachment_LargestPhotoSelected(t *testing.T) {
	sizes := []telegramPhotoSize{
		{FileID: "small", Width: 90, Height: 90},
		{FileID: "big", Width: 1280, Height: 960},
		{FileID: "medium", Width: 320, Height: 320},
	}

	msg := &telegramMessage{Photo: sizes}
	att := attachmentOf(msg)
	require.NotNil(t, att)
	assert.Equal(t, "big", att.fileID)
}

func TestAttachment_PhotoAndAudioNameFallbacks(t *testing.T) {
	for _, test := range []struct {
		name string
		msg  *telegramMessage
	}{
		{name: "photo.jpg", msg: &telegramMessage{Photo: []telegramPhotoSize{{FileID: "p1"}}}},
		{name: "video.mp4", msg: &telegramMessage{Video: &telegramVideo{FileID: "v1"}}},
		{name: "audio.mpeg", msg: &telegramMessage{Audio: &telegramAudio{FileID: "a1", MimeType: "audio/mpeg"}}},
		{name: "audio.x-m4a", msg: &telegramMessage{Audio: &telegramAudio{FileID: "a2", MimeType: "audio/x-m4a"}}},
		{name: "document", msg: &telegramMessage{Document: &telegramDocument{FileID: "d1"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			api := &fakeAttachmentAPI{getFilePath: "files/unnamed", payload: []byte("data")}
			controller := &fakeController{}
			m := newAttachmentTestManager(t, api, controller)
			m.handleAttachment(t.Context(), test.msg, attachmentOf(test.msg), 99)
			require.Len(t, controller.uploadCalls, 1)
			assert.Equal(t, test.name, controller.uploadCalls[0].name)
			require.Len(t, controller.messageCalls, 1)
			assert.Empty(t, controller.messageCalls[0].Message)
			assert.Equal(t, []string{"/uploaded/" + test.name}, controller.messageCalls[0].FilePaths)
		})
	}
}

func TestAttachment_UnnamedDocumentDoesNotInheritAudioPrefix(t *testing.T) {
	t.Parallel()

	msg := &telegramMessage{
		Document: &telegramDocument{FileID: "d1", FileName: "", MimeType: "application/pdf"},
	}
	api := &fakeAttachmentAPI{getFilePath: "documents/file_1.pdf", payload: []byte("pdf")}
	controller := &fakeController{}
	m := newAttachmentTestManager(t, api, controller)
	m.handleAttachment(t.Context(), msg, attachmentOf(msg), 99)
	require.Len(t, controller.uploadCalls, 1)
	assert.Equal(t, "document.pdf", controller.uploadCalls[0].name)
}

func TestAttachment_EmptyDownloadRepliesWithoutInjection(t *testing.T) {
	t.Parallel()

	api := &fakeAttachmentAPI{getFilePath: "documents/report.pdf"}
	controller := &fakeController{}
	m := newAttachmentTestManager(t, api, controller)
	msg := &telegramMessage{Document: &telegramDocument{FileID: "doc-6", FileName: "report.pdf"}}
	m.handleAttachment(t.Context(), msg, attachmentOf(msg), 99)
	assert.Empty(t, controller.uploadCalls)
	assert.Empty(t, controller.messageCalls)
	require.Len(t, api.sentMessages, 1)
	assert.Equal(t, "❌ Failed to save report.pdf: content must not be empty", api.sentMessages[0])
}

func TestAttachment_UploadFailureRepliesWithoutInjection(t *testing.T) {
	t.Parallel()

	api := &fakeAttachmentAPI{getFilePath: "documents/report.pdf", payload: []byte("report")}
	controller := &fakeController{uploadErr: errors.New("session 99 not found")}
	m := newAttachmentTestManager(t, api, controller)
	msg := &telegramMessage{Document: &telegramDocument{FileID: "doc-5", FileName: "report.pdf"}}
	m.handleAttachment(t.Context(), msg, attachmentOf(msg), 99)
	assert.Empty(t, controller.messageCalls)
	require.Len(t, api.sentMessages, 1)
	assert.Equal(t, "❌ Failed to save report.pdf: session 99 not found", api.sentMessages[0])
}
