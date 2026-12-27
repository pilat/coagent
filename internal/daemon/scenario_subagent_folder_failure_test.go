package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AGoneFolderEndsTheSubagentsRoundAndTellsTheUserOnce(t *testing.T) {
	var calls atomic.Int64
	respond := crashWindowRespond(true)
	h := newHarness(t, harnessOptions{respond: func(system string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "CHILD_TASK") {
			calls.Add(1)
			if strings.Contains(lastUserText(messages), completionNudgeMarker) {
				return textReply("confirmation only")
			}
			return textReply("round one answer")
		}
		return respond(system, messages)
	}})
	collector := h.collect()
	root := h.send("start the child", nil)
	child := h.waitLink(root, taskCallID).ChildID
	h.waitDelivered(child)
	h.waitAnswer(root, "parent got the child result")
	assert.Equal(t, "round one answer", h.link(child).Result)
	before := calls.Load()
	workDir := h.workDir()
	displaced := filepath.Join(t.TempDir(), "unavailable-project")
	require.NoError(t, os.Rename(workDir, displaced))
	t.Cleanup(func() {
		if _, err := os.Stat(displaced); err == nil {
			require.NoError(t, os.Rename(displaced, workDir))
		}
	})
	h.followUp(root, child, "CHILD_TASK refused by missing folder")
	h.waitUntil("one root notice for the missing folder", func() bool {
		return h.countOutbox(root, func(text string) bool { return strings.Contains(text, "Session error:") }) == 1 &&
			!h.mgr.HasActiveLoop(root)
	})
	var notice string
	for _, row := range h.outbox(root) {
		if strings.Contains(row.Content, "Session error:") {
			notice = row.Content
		}
	}
	collector.waitMessage(root, notice)
	reason, _, _ := strings.Cut(strings.TrimPrefix(notice, "⚠️ Session error: "), "\n\n")
	link := h.link(child)
	assert.Equal(t, sessionwire.SubagentStateError, link.State)
	assert.Contains(t, link.Result, reason)
	assert.Contains(t, link.Result, "Last answer before the interruption:\nround one answer")
	assert.NotContains(t, link.Result, "confirmation only")
	require.NoError(t, os.Rename(displaced, workDir))
	h.say(root, "folder restored, read the result")
	h.waitUntil("parent reads both completions", func() bool {
		return countSubagentCompletions(h.messages(root), child) == 2 && !h.mgr.HasActiveLoop(root)
	})
	h.waitAnswer(root, "parent got the child result")
	assert.Equal(t, 1, countPublishedMessage(collector.snapshot(), root, notice))
	assert.Equal(t, 1, h.countOutbox(root, func(text string) bool { return strings.Contains(text, "Session error:") }))
	assert.Equal(t, before, calls.Load())
	h.requireInboxDrained(child)
	h.requireRoundsAgree(child)
}
