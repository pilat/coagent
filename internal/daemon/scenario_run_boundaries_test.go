package daemon

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

type panickingRootCommitAgent struct {
	agent.Server
	once     sync.Once
	panicked chan struct{}
}

func TestScenario_ASubagentsToolsEndBeforeItsOutcomeArrives(t *testing.T) {
	for _, background := range []bool{false, true} {
		t.Run(fmt.Sprintf("background=%t", background), func(t *testing.T) {
			fake := newFakeMCPServer(t, "pong", false)
			observed := make(chan int, 8)
			parentObserved := make(chan struct{})
			var parentOnce sync.Once
			respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
				if hasUserContaining(messages, "CHILD_WORK") {
					return textReply("child answer")
				}
				if hasUserContaining(messages, "<subagent_completion>") ||
					(!background && hasToolResultFor(messages, tool.IDTask)) {
					observed <- fake.exitedNoFail()
					parentOnce.Do(func() { close(parentObserved) })
					return textReply("parent received child")
				}
				if hasToolResultFor(messages, tool.IDTask) {
					return textReply("child launched")
				}
				if hasUserContaining(messages, "SPAWN_CHILD") {
					return callReply(taskCallID, tool.IDTask, fmt.Sprintf(
						`{"prompt":"CHILD_WORK","description":"c","subagent_type":"general","background":%t}`,
						background,
					))
				}
				if hasToolResultFor(messages, tool.IDMCPAdd) {
					return textReply("registered")
				}
				return callReply("add-1", tool.IDMCPAdd, fake.addParams("fake", "project"))
			}
			h := newHarness(t, harnessOptions{respond: respond})
			h.decorateAgent = func(server agent.Server) agent.Server {
				return &retirementOrderGate{
					Server:   server,
					links:    h.links,
					observed: parentObserved,
				}
			}
			root := h.ask("/config register the fake server", "registered")
			h.say(root, "SPAWN_CHILD now")
			h.waitUntil("parent consumes child outcome", func() bool {
				return lastAssistantTextDTO(h.messages(root)) == "parent received child" && !h.mgr.HasActiveLoop(root)
			})
			link := h.waitLink(root, taskCallID)
			h.waitDelivered(link.ChildID)
			require.NotEmpty(t, observed)
			for len(observed) > 0 {
				assert.GreaterOrEqual(t, <-observed, 1, "the child's MCP process exits before the parent's request")
			}
			assert.GreaterOrEqual(t, fake.count(t, "spawn"), 2)
			assert.Contains(t, link.Result, "child answer")
			assert.Equal(t, 1, h.countOutbox(root, func(text string) bool { return text == "parent received child" }))
		})
	}
}

func TestScenario_APanicInARootRunStaysSilent(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	collector := h.collect()
	panicked := make(chan struct{})
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &panickingRootCommitAgent{
			Server:   server,
			panicked: panicked,
		}
	}
	root := h.send("first input", nil)
	waitForScenarioSignal(t, panicked, "root Commit panic")
	h.waitUntil("panicked runner leaves", func() bool { return !h.mgr.HasActiveLoop(root) })
	assert.Empty(t, visibleEventMessages(collector.snapshot(), root))
	assert.Zero(t, h.countOutbox(root, func(text string) bool { return text != "" }))
	h.reply(root, "next input", "done")
	assert.True(t, hasUserContaining(h.messages(root), "next input"))
	assert.Zero(t, h.countOutbox(root, func(text string) bool { return strings.Contains(text, "Session error") }))
}

func TestScenario_AFailedAssemblyReportsOnceAndRetries(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	collector := h.collect()
	root := h.createRoot(nil)
	workDir := h.workDir()
	displaced := filepath.Join(t.TempDir(), "unavailable-project")
	require.NoError(t, os.Rename(workDir, displaced))
	t.Cleanup(func() {
		if _, err := os.Stat(displaced); err == nil {
			require.NoError(t, os.Rename(displaced, workDir))
		}
	})
	input, err := h.store.Enqueue(h.ctx, sessionstore.Input{
		SessionID: root,
		Source:    sessionwire.InputSourceUser,
		Content:   "preserved input",
	})
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, h.mgr.start(h.ctx, root))
		h.waitUntil("failed assembly parks", func() bool { return !h.mgr.HasActiveLoop(root) })
	}
	rows := h.outbox(root)
	require.Len(t, rows, 1)
	assert.Contains(t, rows[0].Content, "⚠️ Session error: assemble session: ")
	assert.Contains(t, rows[0].Content, fmt.Sprintf(
		"assemble session: resolve project root: directory %q does not exist",
		workDir,
	))
	assert.Contains(t, rows[0].Content, "The session is still alive — send a message to retry.")
	pending, err := h.store.PeekPending(h.ctx, root)
	require.NoError(t, err)
	assert.Equal(t, input.Input.ID, pending.ID)
	collector.waitMessage(root, rows[0].Content)
	assert.Equal(t, []string{rows[0].Content}, visibleEventMessages(collector.snapshot(), root))
	require.NoError(t, os.Rename(displaced, workDir))
	h.reply(root, "retry now", "done")
	assert.True(t, hasUserContaining(h.messages(root), "preserved input"))
	assert.True(t, hasUserContaining(h.messages(root), "retry now"))
	h.requireInboxDrained(root)
	assert.Equal(t, 1, h.countOutbox(root, func(text string) bool { return strings.Contains(text, "Session error") }))
}

func (a *panickingRootCommitAgent) Commit(
	ctx context.Context,
	commit sessionwire.Commit,
) (*sessionwire.CommitResult, error) {
	if commit.ObserveBudget && commit.State.Iteration != nil && *commit.State.Iteration > 0 {
		a.once.Do(func() {
			close(a.panicked)
			panic("root Commit panic")
		})
	}
	return a.Server.Commit(ctx, commit)
}
