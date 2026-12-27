package daemon

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestScenario_SourceEditsReachTheNextRun(t *testing.T) {
	f := newSourcesFixture(t)
	f.hook(t, "hook-before")
	requests := &sourcesRequests{}
	h := f.harness(t, sourceEditsRespond, requests)
	root := h.send("SOURCE_ROOT_BEGIN", nil)
	child := h.waitLink(root, "source-child").ChildID
	h.waitUntil("child suspended in its first run", func() bool {
		return countAssistantToolCallsFor(h.messages(child), tool.IDSleep) == 1 && !h.mgr.HasActiveLoop(child)
	})
	h.waitAnswer(root, "root before")
	before, err := h.store.LoadActiveMessages(h.ctx, root)
	require.NoError(t, err)
	require.NotEmpty(t, before)
	opening := *before[0]
	require.Contains(t, opening.Content, "Global instructions before.")
	assert.Contains(t, lastToolResultContent(h.messages(root), "ls"), "hook-before")
	assertSourceRun(t, requests.forSession(t, root)[0], false)
	assertSourceRun(t, requests.forSession(t, child)[0], false)
	assert.True(t, strings.HasPrefix(providerSystemText(requests.forSession(t, child)[0]), "Global type before."))
	agentBefore := h.treeAgent(root)

	applySourceEdits(t, f)
	h.reply(root, "SOURCE_ROOT_NEXT", "root after")
	rootRuns := requests.forSession(t, root)
	assertSourceRun(t, rootRuns[len(rootRuns)-1], true)
	assert.Contains(t, lastToolResultContent(h.messages(root), "ls"), "hook-after")

	h.followUp(root, child, "SOURCE_CHILD_NEXT")
	h.waitAnswer(child, "child after")
	h.waitDelivered(child)
	h.waitAnswer(root, "root after")
	childRuns := requests.forSession(t, child)
	latest := childRuns[len(childRuns)-1]
	assert.True(t, strings.HasPrefix(providerSystemText(latest), "Global type after."))
	assertSourceRun(t, latest, true)
	assert.Contains(t, lastToolResultContent(h.messages(child), "ls"), "hook-after")
	assert.Same(t, agentBefore, h.treeAgent(root), "edits must not need a new tree agent")
	after, err := h.store.LoadActiveMessages(h.ctx, root)
	require.NoError(t, err)
	require.NotEmpty(t, after)
	assert.Equal(t, opening, *after[0], "the stored opening row is immutable")
	fresh := h.ask("SOURCE_FRESH", "fresh done")
	freshRequests := requests.forSession(t, fresh)
	texts := openingUserTexts(t, freshRequests[0])
	assert.Contains(t, texts[0], "Global instructions after.")
	assert.NotContains(t, texts[0], "Global instructions before.")
}

func applySourceEdits(t *testing.T, f sourcesFixture) {
	t.Helper()
	writeSourcesFile(t, filepath.Join(f.home, ".coagent", "skills", "added-guide", "SKILL.md"),
		skillDoc("added-guide", "New global guide description", "New global guide body."))
	f.hook(t, "hook-after")
	writeSourcesFile(t, filepath.Join(f.home, ".coagent", "agents", "global-type.md"),
		sourcesAgentDoc("global-type", "Changed global type description", "Global type after."))
	writeSourcesFile(t, filepath.Join(f.home, ".coagent", "AGENTS.md"), "Global instructions after.\n")
}

func assertSourceRun(t *testing.T, request providerRequest, changed bool) {
	t.Helper()
	assert.Equal(t, changed, strings.Contains(providerSystemText(request), "**added-guide**"))
	var opening string
	for _, message := range request.Messages {
		if message.Role == llmwire.RoleUser {
			opening = string(message.Content)
			break
		}
	}
	assert.Contains(t, opening, "Global instructions before.")
	assert.NotContains(t, opening, "Global instructions after.")
}

func sourceEditsRespond(system string, messages []llmwire.Message) *llmwire.Response {
	if strings.HasPrefix(system, "Global type ") {
		if hasUserContaining(messages, "SOURCE_CHILD_NEXT") {
			if toolResultForCallID(messages, "child-after") != nil {
				return textReply("child after")
			}
			return callReply("child-after", "ls", `{"path":"."}`)
		}
		return callReply("source-sleep", tool.IDSleep, `{"duration":"1h","reason":"wait for source edit"}`)
	}
	if hasUserContaining(messages, "SOURCE_FRESH") {
		return textReply("fresh done")
	}
	if hasUserContaining(messages, "SOURCE_ROOT_NEXT") {
		if toolResultForCallID(messages, "root-after") != nil {
			return textReply("root after")
		}
		return callReply("root-after", "ls", `{"path":"."}`)
	}
	if toolResultForCallID(messages, "root-before") == nil {
		return callReply("root-before", "ls", `{"path":"."}`)
	}
	if toolResultForCallID(messages, "source-child") == nil {
		return callReply(
			"source-child",
			tool.IDTask,
			`{"prompt":"SOURCE_CHILD_BEGIN","description":"source freshness","subagent_type":"global-type","background":true}`,
		)
	}
	return textReply("root before")
}
