package daemon

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
)

func TestToolCall_ArgumentsMaskBeforeEveryCut(t *testing.T) {
	const secret = "token&tail"
	const masked = `{"value":"[REDACTED]"}`
	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	seedProcessCalls(t, h, root, []llmwire.ToolCall{{
		ID:        "cut",
		Name:      "read",
		Arguments: []byte(`{"value":"\u0074oken\u0026tail"}`),
	}})
	control := toolCallController(t, h)

	for size := 1; size <= len(masked)+3; size++ {
		t.Run(fmt.Sprintf("max_bytes=%d", size), func(t *testing.T) {
			detail, err := control.ToolCall(h.ctx, root, "cut", size)
			require.NoError(t, err)
			end := min(size, len(masked))
			assert.Equal(t, masked[:end], detail.Arguments.Text, "mask precedes the byte cut")
			assert.Equal(t, int64(len(masked)-end), detail.Arguments.OmittedBytes)
			assert.NotContains(t, detail.Arguments.Text, "token", "raw text leaks a secret prefix")

			for _, value := range decodedArgumentStrings(detail.Arguments.Text) {
				assert.NotContains(t, value, "token", "unfinished string leaks a secret prefix")
			}
		})
	}
}

func TestToolCall_IsBoundedAndSaysWhatItOmits(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	secret := "private-boundary-value"
	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	args := `{"text":"界` + secret + `more"}`
	result := "界" + secret + "tail" + string([]byte{0xff})
	seedProcessCalls(t, h, root, []llmwire.ToolCall{{ID: "bounded", Name: "read", Arguments: []byte(args)}})
	seedCallResult(t, h, root, "bounded", result, false)
	control := toolCallController(t, h)

	for limit := 1; limit <= len(args)+5; limit++ {
		detail, err := control.ToolCall(h.ctx, root, "bounded", limit)
		require.NoError(t, err)

		for _, tc := range []struct {
			got controllerapi.ClippedText
			raw string
		}{
			{got: detail.Arguments, raw: args}, {got: detail.Result, raw: result},
		} {
			masked := strings.ToValidUTF8(logger.Redact(tc.raw), "�")
			end := min(limit, len(masked))

			for end > 0 && !utf8.ValidString(masked[:end]) {
				end--
			}

			assert.Equal(t, masked[:end], tc.got.Text)
			assert.Equal(t, int64(len(masked)-end), tc.got.OmittedBytes)
		}
	}
}

func TestToolCall_RefusesACallTheSessionDidNotMake(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root, other := h.createRoot(nil), h.createRoot(nil)
	child := h.createUnlinkedChild(root)

	for _, tc := range []struct {
		owner int64
		id    string
	}{
		{owner: root, id: "root"},
		{owner: child, id: "child"},
		{owner: other, id: "other"},
		{owner: root, id: "duplicate"},
		{owner: root, id: "duplicate"},
	} {
		seedProcessCalls(t, h, tc.owner, []llmwire.ToolCall{{ID: tc.id, Name: "ls", Arguments: []byte(`{}`)}})
	}

	control := toolCallController(t, h)

	for _, tc := range []struct {
		owner int64
		id    string
	}{
		{owner: root, id: "other"},
		{owner: root, id: "child"},
		{owner: child, id: "root"},
		{owner: root, id: "unknown"},
		{owner: root, id: "duplicate"},
	} {
		_, err := control.ToolCall(h.ctx, tc.owner, tc.id, 100)
		require.EqualError(t, err, "read tool call: tool call "+tc.id+" not found")
	}
}

func TestToolCall_SaysWhenItHasNoResult(t *testing.T) {
	h := newHarness(t, harnessOptions{
		respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
			return callReply("blocked", "sleep", `{"duration":"1h"}`)
		},
	})
	h.startInboxWake()
	root := h.send("wait", nil)
	h.waitUntil("sleep pending", func() bool {
		return countAssistantToolCallsFor(h.messages(root), "sleep") > 0 && !h.mgr.HasActiveLoop(root)
	})
	control := toolCallController(t, h)
	detail, err := control.ToolCall(h.ctx, root, "blocked", 10000)
	require.NoError(t, err)
	assert.Equal(t, controllerapi.ToolCallPending, detail.Call.State)
	assert.Empty(t, detail.Result.Text)
	h.say(root, "/stop")
	h.waitUntil("stop settled", func() bool { return toolResultForCallID(h.messages(root), "blocked") != nil })
	detail, err = control.ToolCall(h.ctx, root, "blocked", 10000)
	require.NoError(t, err)
	assert.Equal(t, controllerapi.ToolCallFailed, detail.Call.State)
	assert.Equal(t, toolResultForCallID(h.messages(root), "blocked").Content, detail.Result.Text)
}
