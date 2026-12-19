package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
)

func TestHarnessScenario_WorkToolStepsPublishOneMessageEach(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if toolResultForCallID(messages, "text-ls") != nil {
			return textReply("Work complete.")
		}
		if toolResultForCallID(messages, "silent-ls") != nil {
			return assistantCalls("Checking files", llmwire.ToolCall{
				ID: "text-ls", Name: "ls", Arguments: []byte(`{"path":"."}`),
			})
		}
		return assistantCalls(" \n", llmwire.ToolCall{
			ID: "silent-ls", Name: "ls", Arguments: []byte(`{"path":"."}`),
		}, llmwire.ToolCall{ID: "silent-glob", Name: "glob", Arguments: []byte(`{"pattern":"*.go"}`)})
	}})
	collector := h.collect()
	root := h.send("inspect files", nil)
	collector.waitIdleAfter(root, "Work complete.")
	assert.Equal(t, 1, assistantSayCount(t, h, root, "Work complete."))
	assertNarratedOutputOrder(t, h, root, "→ ls: `.`\n→ glob: `*.go`", "Checking files\n\n→ ls: `.`", "Work complete.")
	for _, message := range h.messages(root) {
		assert.NotContains(t, message.Content, "→ ls:", "the trail belongs only to the output log")
	}
	assert.Equal(t, 1, countPublishedMessage(collector.snapshot(), root, "→ ls: `.`\n→ glob: `*.go`"))
	assertHarnessTrace(t, h, "tool_trail_work_steps.json", collector.snapshot(), root)
}

func TestHarnessScenario_SubagentToolStepsHaveNoOutbox(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "TRAIL_CHILD") {
			if hasToolResultFor(messages, "ls") {
				return textReply("child complete")
			}
			return assistantCalls("Child inspecting", llmwire.ToolCall{
				ID: "child-ls", Name: "ls", Arguments: []byte(`{"path":"."}`),
			})
		}
		if hasToolResultFor(messages, "task") {
			return textReply("Parent complete.")
		}
		return callReply(
			"trail-child",
			"task",
			`{"prompt":"TRAIL_CHILD","description":"inspect child","subagent_type":"general"}`,
		)
	}})
	root := h.send("inspect with a child", nil)
	h.waitUntil("parent finished", func() bool {
		return lastAssistantTextDTO(h.messages(root)) == "Parent complete." && !h.mgr.HasActiveLoop(root)
	})
	link := h.linkByCall(root, "trail-child")
	require.NotNil(t, link)
	assert.Empty(t, h.outbox(link.ChildID))
	assert.Equal(t, 1, countToolResultsFor(h.messages(link.ChildID), "ls"))
	for _, row := range h.outbox(root) {
		assert.NotContains(t, row.Content, "Child inspecting")
	}
}

func TestHarnessScenario_AStopHookContinuationShowsItsWorkSteps(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if toolResultForCallID(messages, "verify-ls") != nil {
			return textReply("answer B")
		}
		if hasUserContaining(messages, "verify it first") {
			return assistantCalls("", llmwire.ToolCall{
				ID:        "verify-ls",
				Name:      "ls",
				Arguments: []byte(`{"path":"."}`),
			})
		}
		return textReply("answer A")
	}})
	dir := filepath.Join(h.workDir(), ".claude")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	settings := `{"hooks":{"Stop":[{"hooks":[{"type":"command",` +
		`"command":"test -e .stopped && exit 0; touch .stopped; echo verify it first >&2; exit 2"}]}]}}`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "settings.json"), []byte(settings), 0o600))
	collector := h.collect()
	root := h.send("complete the request", nil)
	events := collector.waitIdleAfter(root, "answer B")
	assert.True(t, hasAssistantText(h.messages(root), "answer A"))

	var published []string
	for _, row := range h.outbox(root) {
		assert.NotContains(t, row.Content, "answer A")
		if strings.TrimSpace(row.Content) != "" {
			published = append(published, row.Content)
		}
	}
	assert.Equal(t, []string{"→ ls: `.`", "answer B"}, published)
	assert.Equal(t, published, visibleEventMessages(events, root))
}

func assistantCalls(text string, calls ...llmwire.ToolCall) *llmwire.Response {
	return &llmwire.Response{Text: text, ToolCalls: calls}
}

func assistantSayCount(t *testing.T, h *harness, id int64, text string) int {
	t.Helper()
	var count int
	require.NoError(t, h.db.QueryRowContext(context.Background(), `SELECT count(*) FROM session_outbox
		WHERE session_id = ? AND type = 'message'
		AND source_key LIKE 'message:%' AND content = ?`, id, text).Scan(&count))

	return count
}
