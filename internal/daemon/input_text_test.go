package daemon

import (
	"strings"
	"testing"
	"unicode/utf8"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/localapi"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestListInputs_MasksEverySenderExceptTheHumanWithoutClipping(t *testing.T) {
	const registered = "made-up-input-value"

	h := newHarness(t, harnessOptions{})
	sender := h.createRoot(nil)
	logger.SetRedactedValues([]string{registered})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	transport, err := localapi.NewInProcess(t.Context(), newTestController(h.mgr)).Transport("alpha")
	require.NoError(t, err)
	client := coagentv1connect.NewSessionServiceClient(connect.NewClient(transport))
	padding := strings.Repeat("a", 4100)
	longText := padding + " " + registered
	senderName := "sender " + registered

	for _, test := range []struct {
		name       string
		source     sessionwire.InputSource
		attributes map[string]any
		sender     coagentv1.InputSender
		invalid    bool
	}{
		{
			name:       "session",
			source:     sessionwire.InputSourceAgent,
			attributes: map[string]any{sessionwire.InputAttributeSenderSessionID: sender},
			sender:     coagentv1.InputSender_INPUT_SENDER_SESSION,
		},
		{
			name:       "app",
			source:     sessionwire.InputSourceAgent,
			attributes: map[string]any{sessionwire.InputAttributeSenderApp: "bot"},
			sender:     coagentv1.InputSender_INPUT_SENDER_APP,
		},
		{
			name:   "schedule",
			source: sessionwire.InputSourceSchedule,
			sender: coagentv1.InputSender_INPUT_SENDER_SCHEDULE,
		},
		{
			name:   "human",
			source: sessionwire.InputSourceUser,
			sender: coagentv1.InputSender_INPUT_SENDER_HUMAN,
		},
		{
			name:    "malformed UTF-8",
			source:  sessionwire.InputSourceAgent,
			sender:  coagentv1.InputSender_INPUT_SENDER_SESSION,
			invalid: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := h.createRoot(nil)
			content := longText
			want := padding + " [REDACTED]"
			wantName := "sender [REDACTED]"
			if test.source == sessionwire.InputSourceUser {
				want = content
				wantName = senderName
			}

			if test.invalid {
				content += string([]byte{0xff})
				want += "�"
			}

			if test.attributes == nil {
				test.attributes = make(map[string]any)
			}

			test.attributes[sessionwire.InputAttributeSenderName] = senderName
			queued, err := h.store.Enqueue(t.Context(), sessionstore.Input{
				SessionID:  root,
				Source:     test.source,
				Content:    content,
				Attributes: test.attributes,
			})
			require.NoError(t, err)
			response, err := client.ListInputs(t.Context(), &coagentv1.ListInputsRequest{
				SessionId: root,
				Limit:     10,
			})
			require.NoError(t, err)
			var found bool

			for _, input := range response.GetInputs() {
				if input.GetId() != queued.Input.ID {
					continue
				}

				assert.Equal(t, want, input.GetText())
				assert.True(t, utf8.ValidString(input.GetText()))
				assert.Equal(t, test.sender, input.GetSender())
				assert.Equal(t, wantName, input.GetSenderName())
				found = true
			}

			require.True(t, found)
			var stored string

			err = h.db.QueryRowContext(t.Context(), "SELECT raw_content FROM session_inbox WHERE id = ?", queued.Input.ID).
				Scan(&stored)
			require.NoError(t, err)
			assert.Equal(t, content, stored)
		})
	}
}
