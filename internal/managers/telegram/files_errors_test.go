package telegram

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/managerdelivery"
)

func TestSendFile_ClassifiesUploadRefusals(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name       string
		content    []byte
		response   string
		method     string
		class      managerdelivery.SendClass
		retryAfter time.Duration
	}{
		{
			name:     "document bad request",
			content:  []byte("%PDF-report"),
			method:   "sendDocument",
			response: `{"ok":false,"error_code":400,"description":"bad document"}`,
			class:    managerdelivery.SendRowPermanent,
		},
		{
			name:     "document forbidden",
			content:  []byte("%PDF-report"),
			method:   "sendDocument",
			response: `{"ok":false,"error_code":403,"description":"bot blocked"}`,
			class:    managerdelivery.SendChatFailure,
		},
		{
			name:       "document rate limited",
			content:    []byte("%PDF-report"),
			method:     "sendDocument",
			response:   `{"ok":false,"error_code":429,"description":"retry later","parameters":{"retry_after":17}}`,
			class:      managerdelivery.SendTransient,
			retryAfter: 17 * time.Second,
		},
		{
			name:     "document server failure",
			content:  []byte("%PDF-report"),
			method:   "sendDocument",
			response: `{"ok":false,"error_code":500,"description":"server failed"}`,
			class:    managerdelivery.SendTransient,
		},
		{
			name:       "photo rate limited",
			content:    []byte{0x89, 'P', 'N', 'G'},
			method:     "sendPhoto",
			response:   `{"ok":false,"error_code":429,"description":"retry later","parameters":{"retry_after":17}}`,
			class:      managerdelivery.SendTransient,
			retryAfter: 17 * time.Second,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			recorder := &delayedTelegramRecorder{uploadResponses: []string{test.response}}
			manager := fileTestManager(t, test.content)
			manager.fileClient = &http.Client{Transport: recorder}
			result := (&outputTransport{manager: manager}).SendFile(t.Context(), 7,
				managerdelivery.ChatRow{
					ID:   11,
					File: &managerdelivery.ChatFile{Path: "/copy/report", Size: int64(len(test.content))},
				}, "**#7 project**")

			assert.Equal(t, test.class, result.Class)
			assert.Equal(t, test.retryAfter, result.RetryAfter)
			assert.NotEmpty(t, result.Reason)
			calls := recorder.snapshot()
			require.Len(t, calls, 1, "a refused photo is retried as a document only after HTTP 400")
			assert.Equal(t, test.method, calls[0].Method)
			assert.Equal(t, test.content, calls[0].Content)
		})
	}
}

func TestSendFile_ChatCancellationDuringUploadIsTransient(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	manager := fileTestManager(t, []byte("report"))
	var uploads int
	manager.fileClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		uploads++
		assert.Equal(t, "sendDocument", filepath.Base(request.URL.Path))
		cancel()
		<-request.Context().Done()

		return nil, request.Context().Err()
	})}
	result := (&outputTransport{manager: manager}).SendFile(
		ctx,
		7,
		managerdelivery.ChatRow{
			ID:   11,
			File: &managerdelivery.ChatFile{Path: "/copy/report.txt", Size: 6},
		},
		"**#7 project**",
	)

	require.ErrorIs(t, ctx.Err(), context.Canceled)
	assert.Equal(t, managerdelivery.SendTransient, result.Class)
	assert.Zero(t, result.RetryAfter)
	assert.Equal(t, 1, uploads)
}
