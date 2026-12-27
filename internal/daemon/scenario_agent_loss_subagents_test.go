package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_ALostAgentsSubagentsGoOn(t *testing.T) {
	directory := t.TempDir()
	foreground := filepath.Join(directory, "foreground")
	background := filepath.Join(directory, "background")
	foregroundRecovered := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { closeOnce(release) })
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "LOSS_FOREGROUND") {
			if hasToolResultFor(messages, "bash") {
				closeOnce(foregroundRecovered)
				<-release
				return textReply("foreground result")
			}
			return callReply(
				"foreground-bash",
				"bash",
				`{"command":`+mustQuoteJSON("echo started > '"+foreground+"'; sleep 60")+`}`,
			)
		}
		if hasUserContaining(messages, "LOSS_BACKGROUND") {
			if hasToolResultFor(messages, "bash") {
				return textReply("background result")
			}
			return callReply(
				"background-bash",
				"bash",
				`{"command":`+mustQuoteJSON("echo started > '"+background+"'; sleep 60")+`}`,
			)
		}
		if toolResultForCallID(messages, "foreground-task") != nil {
			return textReply("both children finished")
		}
		if toolResultForCallID(messages, "background-task") != nil {
			return callReply("foreground-task", "task",
				`{"prompt":"LOSS_FOREGROUND","description":"foreground work","subagent_type":"general"}`)
		}
		return callReply("background-task", "task",
			`{"prompt":"LOSS_BACKGROUND","description":"background work","subagent_type":"general","background":true}`)
	}})
	collector := h.collect()
	root := h.send("start both children", nil)
	h.waitUntil("both children's commands started", func() bool {
		_, foregroundErr := os.Stat(foreground)
		_, backgroundErr := os.Stat(background)
		return foregroundErr == nil && backgroundErr == nil
	})
	backgroundLink := h.waitLink(root, "background-task")
	foregroundLink := h.waitLink(root, "foreground-task")
	h.loseAgent(root)
	waitForScenarioSignal(t, foregroundRecovered, "foreground child resumed without repeating bash")
	h.waitDelivered(backgroundLink.ChildID)
	closeOnce(release)
	collector.waitIdleAfter(root, "both children finished")
	for _, child := range []int64{backgroundLink.ChildID, foregroundLink.ChildID} {
		h.waitDelivered(child)
		link := h.link(child)
		assert.Equal(t, sessionwire.SubagentStateCompleted, link.State)
		var deliveries int
		require.NoError(t, h.db.QueryRowContext(h.ctx, `SELECT COUNT(*) FROM session_inbox
			WHERE session_id = ? AND ((source = 'call_result' AND json_extract(attributes, '$.call_id') = ?)
			OR (source = 'subagent' AND json_extract(attributes, '$.child_id') = ?))`,
			root, link.TaskCallID, child).Scan(&deliveries))
		assert.Equal(t, 1, deliveries)
		assert.Equal(t, interruptedCallNotice, lastToolResultContent(h.messages(child), "bash"))
		h.requireRoundsAgree(child)
	}
	result := toolResultForCallID(h.messages(root), "foreground-task")
	require.NotNil(t, result)
	assert.Contains(t, result.Content, "foreground result")
	assert.NotContains(t, result.Content, "crashed")
	assert.Zero(t, recoveryErrorCount(collector, root))
	assert.Equal(t, 1, countPublishedMessage(collector.snapshot(), root, "both children finished"))
}
