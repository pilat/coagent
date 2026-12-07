package daemon

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/transcript"
)

func toolCallController(t *testing.T, h *harness) controllerapi.ChatFocusController {
	t.Helper()

	control, ok := newTestController(h.mgr).ForManager("alpha").(controllerapi.ChatFocusController)
	require.True(t, ok)

	return control
}

func seedCallResult(t *testing.T, h *harness, owner int64, call, content string, failed bool) {
	t.Helper()

	_, err := h.store.Commit(h.ctx, sessionstore.Commit{
		SessionID: owner,
		Messages: []*transcript.Message{{
			Role:       llmwire.RoleTool,
			ToolCallID: call,
			ToolName:   "read",
			Content:    content,
			ToolError:  failed,
		}},
	})
	require.NoError(t, err)
}

func decodedArgumentStrings(text string) []string {
	var values []string

	// Closing each prefix also exposes values in unfinished strings at a byte cut.
	for end := len(text); end > 0; end-- {
		decoder := json.NewDecoder(strings.NewReader(text[:end] + `"`))

		for {
			token, err := decoder.Token()
			if err != nil {
				break
			}

			if value, ok := token.(string); ok {
				values = append(values, value)
			}
		}
	}

	return values
}
