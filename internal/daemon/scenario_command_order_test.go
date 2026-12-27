package daemon

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestHarnessScenario_CommandsAndMessagesKeepTheirOrder(t *testing.T) {
	firstStarted := make(chan struct{})
	firstRelease := make(chan struct{})
	secondStarted := make(chan struct{})
	secondRelease := make(chan struct{})
	var firstOnce sync.Once
	var secondOnce sync.Once

	h := newSkillHarness(t, map[string]string{
		"review": skillDoc("review", "Review a change", "Read the change."),
	}, func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "first busy root") {
			firstOnce.Do(func() {
				close(firstStarted)
				<-firstRelease
			})
		}

		if hasUserContaining(messages, "second busy root") {
			secondOnce.Do(func() {
				close(secondStarted)
				<-secondRelease
			})
		}

		return textReply("ordered work done")
	})
	defer h.shutdown()
	defer closeOnce(firstRelease)
	defer closeOnce(secondRelease)
	first := h.send("first busy root", nil)
	requireBarrierSignal(t, firstStarted, "first root did not reach the model")
	unknown := enqueueOrderedInput(t, h.harness, first, sessionwire.InputSourceUser, "/skill nosuch", nil)
	help := enqueueOrderedInput(t, h.harness, first, sessionwire.InputSourceUser, "/help", nil)
	schedules := enqueueOrderedInput(t, h.harness, first, sessionwire.InputSourceUser, "/schedules", map[string]any{
		"schedules": "stored schedule answer",
	})
	sent := enqueueOrderedInput(t, h.harness, first, sessionwire.InputSourceAgent, "ordered sent text", map[string]any{
		sessionwire.InputAttributeSenderApp: "order-test",
	})
	closeOnce(firstRelease)
	h.waitAnswer(first, "ordered work done")
	h.requireInboxDrained(first)
	rows := orderedHostRows(h.outbox(first))
	require.Len(t, rows, 4)
	assert.Equal(t, fmt.Sprintf("input:%d:rejected", unknown), rows[0].SourceKey)
	assert.Equal(t, "⚠️ prepare user message: skill unavailable: nosuch\nAvailable skills: [review]", rows[0].Content)
	assert.Equal(t, fmt.Sprintf("input:%d:help:result", help), rows[1].SourceKey)
	assert.Equal(t, sessionHelp+"\n`/skill review` — Review a change", rows[1].Content)
	assert.Equal(t, fmt.Sprintf("input:%d:schedules:result", schedules), rows[2].SourceKey)
	assert.Equal(t, "stored schedule answer", rows[2].Content)
	assert.Equal(t, fmt.Sprintf("input:%d:sent", sent), rows[3].SourceKey)
	assert.Equal(t, "↪ from app order-test\n\nordered sent text", rows[3].Content)

	second := h.send("second busy root", nil)
	requireBarrierSignal(t, secondStarted, "second root did not reach the model")
	secondHelp := enqueueOrderedInput(t, h.harness, second, sessionwire.InputSourceUser, "/help", nil)
	skill := enqueueOrderedInput(t, h.harness, second, sessionwire.InputSourceUser, "/skill review", nil)
	closeOnce(secondRelease)
	h.waitAnswer(second, "ordered work done")
	h.requireInboxDrained(second)
	rows = orderedHostRows(h.outbox(second))
	require.Len(t, rows, 2)
	assert.Equal(t, fmt.Sprintf("input:%d:skill_receipt", skill), rows[0].SourceKey)
	assert.Equal(t, "🔧 Activated skill: review", rows[0].Content)
	assert.Equal(t, fmt.Sprintf("input:%d:help:result", secondHelp), rows[1].SourceKey)
	assert.Equal(t, sessionHelp+"\n`/skill review` — Review a change", rows[1].Content)
}

func enqueueOrderedInput(
	t *testing.T,
	h *harness,
	sessionID int64,
	source sessionwire.InputSource,
	content string,
	attributes map[string]any,
) int64 {
	t.Helper()
	input, err := h.store.Enqueue(h.ctx, sessionstore.Input{
		SessionID:  sessionID,
		Source:     source,
		Content:    content,
		Attributes: attributes,
	})
	require.NoError(t, err)

	return input.Input.ID
}

func orderedHostRows(rows []outboxRow) []outboxRow {
	var hostRows []outboxRow

	for _, row := range rows {
		if strings.HasPrefix(row.SourceKey, "input:") {
			hostRows = append(hostRows, row)
		}
	}

	return hostRows
}
