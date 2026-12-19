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
	"github.com/pilat/coagent/internal/orchestrator"
)

func TestHarnessScenario_ASentMessageNeverShowsARegisteredSecret(t *testing.T) {
	const registered = "made-up-sent-secret"
	const content = "please inspect made-up-sent-secret"
	var target int64
	var targetRead atomic.Bool

	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, content) {
			targetRead.Store(true)
		}

		if hasUserContaining(messages, "send the secret message") &&
			!hasToolResultFor(messages, orchestrator.IDSendToSession) {
			return callReply(
				"send-secret",
				orchestrator.IDSendToSession,
				fmt.Sprintf(`{"session_id":%d,"message":%q}`, target, content),
			)
		}

		return textReply("done")
	}})
	logger.SetRedactedValues([]string{registered})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	h.startInboxWake()
	target = h.createRoot(nil)
	caller := modeRoot(t, h)
	h.say(caller, "send the secret message")
	h.waitAnswer(caller, "done")
	h.waitAnswer(target, "done")

	assert.True(t, hasUserContaining(h.messages(target), content), "the target model receives the real text")
	assert.True(t, targetRead.Load(), "the target provider reads the real text")
	var senderRows []outboxRow

	for _, row := range h.outbox(target) {
		assert.NotContains(t, row.Content, registered)
		if strings.HasPrefix(row.Content, "↪ from #") {
			senderRows = append(senderRows, row)
		}
	}

	require.Len(t, senderRows, 1)
	assert.Contains(t, senderRows[0].Content, "please inspect [REDACTED]")
}
