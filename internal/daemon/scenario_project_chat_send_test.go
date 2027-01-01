package daemon

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/projectchat"
)

func TestProjectChat_MasksSentTextInOutputAndToolTrail(t *testing.T) {
	const private = "the draft heading"
	const message = "please inspect " + private
	const masked = "please inspect [REDACTED]"
	var targetRead atomic.Bool
	var target int64
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, message) {
			targetRead.Store(true)
		}
		if hasUserContaining(messages, "send the note") && !hasToolResultFor(messages, projectchat.IDSendToBlock) {
			return callReply(
				"send-note",
				projectchat.IDSendToBlock,
				fmt.Sprintf(`{"session_id":%d,"message":%q}`, target, message),
			)
		}
		return textReply("done")
	}})
	logger.SetRedactedValues([]string{private})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	target = h.createRoot(nil)
	chat := h.openProjectChat()
	h.reply(chat, "send the note", "done")
	waitSettledAnswer(t, h, target, "done")
	assert.True(t, targetRead.Load(), "the target model receives the original message")
	assertAppTurnOver(t, h, target, target, true)

	var sent []string
	for _, row := range h.outbox(target) {
		assert.NotContains(t, row.Content, private)
		if strings.HasPrefix(row.Content, "↪ from #") {
			sent = append(sent, row.Content)
		}
	}
	assert.Equal(t, []string{fmt.Sprintf("↪ from #%d %s\n\n%s", chat, projectChatName, masked)}, sent)

	rows, err := toolCallController(t, h).ChatOutputs(h.ctx, "", chat, 0, 100)
	require.NoError(t, err)
	found := 0
	for _, row := range rows {
		for _, call := range row.ToolCalls {
			if call.ID == "send-note" {
				found++
				assert.Equal(t, projectchat.IDSendToBlock, call.Name)
				assert.Equal(t, masked, call.Argument)
				assert.Contains(t, row.Content, "→ "+call.Name+": `"+call.Argument+"`")
			}
		}
	}
	assert.Equal(t, 1, found)
}
