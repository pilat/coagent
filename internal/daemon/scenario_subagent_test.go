package daemon

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llm/llmtest"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

func TestIntegration_BlockingTaskSuspendsAndResumes(t *testing.T) {
	release := make(chan struct{})
	respond := func(_ string, msgs []llmwire.Message) *llmwire.Response {
		if hasUserContaining(msgs, "CHILD_TASK") {
			<-release // hold the child so we can observe the suspended parent
			return textReply("blocking child done: 7")
		}
		if hasToolResultFor(msgs, "task") {
			return textReply("parent got the child result")
		}
		return callReply(
			taskCallID, "task", `{"prompt":"CHILD_TASK do it","description":"c","subagent_type":"general"}`,
		)
	}
	h := newHarness(t, harnessOptions{respond: respond})
	defer closeOnce(release)
	parentID := h.send("do work then spawn", nil)
	link := h.waitLink(parentID, taskCallID)
	assert.True(t, link.Blocking, "blocking task must create a blocking link")

	// A suspended parent must release its runner slot to prevent child-completion deadlock.
	h.waitUntil("parent suspended", func() bool {
		return !h.mgr.HasActiveLoop(parentID)
	})

	// Release the child — it completes and its result fills the pending task call.
	close(release)
	h.waitDelivered(link.ChildID)
	h.waitUntil("blocking result consumed", func() bool {
		messages := h.messages(parentID)
		return countToolResultsFor(messages, "task") == 1 &&
			lastAssistantTextDTO(messages) == "parent got the child result"
	})
	h.waitAnswer(parentID, "")
	msgs := h.messages(parentID)
	require.NoError(t, llmtest.ValidateToolPairing(msgs))
	assert.Equal(t, 1, countToolResultsFor(msgs, "task"), "the task tool_use is filled by the child result")

	// A fresh parent Chat must consume the delivered result instead of silently suspending on the old task again.
	assert.Equal(t, "parent got the child result", lastAssistantTextDTO(msgs),
		"parent consumed the completion instead of re-suspending")
	res, err := h.mgr.Result(h.ctx, link.ParentID, link.ChildID)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.SubagentStateCompleted, res.State)
	assert.Equal(t, sessionwire.SubagentOutcomeCompleted, res.Outcome, "clean finish → completed outcome")
	assert.Contains(t, res.Output, "blocking child done")
}

func TestIntegration_CompletedForegroundChildAcceptsFollowUpInSameSession(t *testing.T) {
	respond := func(_ string, msgs []llmwire.Message) *llmwire.Response {
		if hasUserContaining(msgs, "CHILD_INITIAL") {
			if hasUserContaining(msgs, "FOLLOW_UP") {
				return textReply("child continuation answer")
			}
			return textReply("child initial answer")
		}
		if hasUserContaining(msgs, "<subagent_completion>") {
			return textReply("parent received continuation")
		}
		if hasToolResultFor(msgs, "task") {
			return textReply("parent received initial answer")
		}
		return callReply(taskCallID, "task", `{"prompt":"CHILD_INITIAL","description":"c","subagent_type":"general"}`)
	}
	h := newHarness(t, harnessOptions{respond: respond})
	parentID := h.send("start foreground child", nil)
	link := h.waitLink(parentID, taskCallID)
	require.True(t, link.Blocking)
	h.waitDelivered(link.ChildID)
	h.waitAnswer(parentID, "")
	h.followUp(link.ParentID, link.ChildID, "FOLLOW_UP answer one more thing")
	h.waitUntil("continuation delivered", func() bool {
		current, linkErr := h.links.GetLink(h.ctx, link.ChildID)
		return linkErr == nil && current != nil && current.Terminal() &&
			current.DeliveredAt != 0 && current.ActivationSeq == 2
	})
	h.waitUntil("parent consumed continuation", func() bool {
		messages := h.messages(parentID)
		return countSubagentCompletions(messages, link.ChildID) == 1 &&
			lastAssistantTextDTO(messages) == "parent received continuation"
	})
	h.waitAnswer(parentID, "")
	continued := h.link(link.ChildID)
	require.NotNil(t, continued)
	assert.False(t, continued.Blocking, "a resolved foreground task continues via async completion")
	assert.Equal(t, int64(2), continued.ActivationSeq)
	messages := h.messages(parentID)
	assert.Equal(t, 1, countToolResultsFor(messages, "task"))
	assert.Equal(t, 1, countSubagentCompletions(messages, link.ChildID))
	assert.Equal(t, "parent received continuation", lastAssistantTextDTO(messages))
}

func TestScenario_SubagentContinuedCheckPublishesLastAnswerAndRenudgesOnFollowUp(t *testing.T) {
	respond := func(_ string, msgs []llmwire.Message) *llmwire.Response {
		if hasUserContaining(msgs, "CHILD_NUDGE") {
			return continuedChildResponse(msgs)
		}
		if hasUserContaining(msgs, "<subagent_completion>") {
			return textReply("parent received follow-up")
		}
		if toolResultForCallID(msgs, "child-task") != nil {
			return textReply("parent received child answer")
		}
		return callReply("child-task", tool.IDTask,
			`{"prompt":"CHILD_NUDGE inspect project","description":"inspect project","subagent_type":"general"}`)
	}
	h := newHarness(t, harnessOptions{respond: respond})
	parentID := h.send("launch child", nil)
	childID := h.waitLink(parentID, "child-task").ChildID
	h.waitUntil("child delivered", func() bool {
		link := h.link(childID)
		return link != nil && link.DeliveredAt != 0 && link.State == sessionwire.SubagentStateCompleted
	})
	assert.Contains(t, h.link(childID).Result, "complete child answer after tool")
	assert.NotContains(t, h.link(childID).Result, "initial child candidate")
	assert.Equal(t, 1, countToolResultsFor(h.messages(childID), "read"))
	assert.Equal(t, 1, countUserCompletions(h.messages(childID), "You ended your previous response"))
	h.followUp(parentID, childID, "FOLLOW_UP answer another question")
	h.waitUntil("follow-up delivered", func() bool {
		link := h.link(childID)
		return link != nil && link.ActivationSeq == 2 && link.DeliveredAt != 0 &&
			strings.Contains(link.Result, "follow-up candidate")
	})
	assert.Equal(t, 2, countUserCompletions(h.messages(childID), "You ended your previous response"))
}

func continuedChildResponse(msgs []llmwire.Message) *llmwire.Response {
	nudges := countUserCompletions(msgs, "You ended your previous response")
	if hasUserContaining(msgs, "FOLLOW_UP") {
		if nudges >= 2 {
			return textReply("follow-up confirmed")
		}
		return textReply("follow-up candidate")
	}
	if toolResultForCallID(msgs, "child-check") != nil {
		return textReply("complete child answer after tool")
	}
	if nudges == 1 {
		return callReply("child-check", "read", `{"file_path":"go.mod"}`)
	}
	return textReply("initial child candidate")
}

func TestIntegration_ScatterGatherBlockingTasks(t *testing.T) {
	callIDs := []string{"sg-1", "sg-2", "sg-3"}
	respond := func(_ string, msgs []llmwire.Message) *llmwire.Response {
		if hasUserContaining(msgs, "CHILD_TASK") {
			return textReply("child done")
		}

		// Once the 3 tasks have been emitted, only return final text — never re-emit (would double-fork).
		if countAssistantToolCallsFor(msgs, "task") > 0 {
			return textReply("all three children done")
		}
		calls := make([]llmwire.ToolCall, len(callIDs))
		for i, id := range callIDs {
			calls[i] = llmwire.ToolCall{
				ID:        id,
				Name:      "task",
				Arguments: []byte(`{"prompt":"CHILD_TASK do it","description":"c","subagent_type":"general"}`),
			}
		}
		return &llmwire.Response{ToolCalls: calls}
	}
	h := newHarness(t, harnessOptions{respond: respond})
	parentID := h.send("scatter gather", nil)

	// All three children are spawned, each bound to its own task call id.
	childIDs := make([]int64, 0, len(callIDs))
	for _, cid := range callIDs {
		callID := cid
		h.waitUntil("child link for "+callID, func() bool {
			link, lerr := h.links.GetLinkByTaskCallID(h.ctx, parentID, callID)
			return lerr == nil && link != nil
		})
		link := h.linkByCall(parentID, callID)
		assert.True(t, link.Blocking)
		childIDs = append(childIDs, link.ChildID)
	}
	for _, childID := range childIDs {
		h.waitDelivered(childID)
	}
	h.waitAnswer(parentID, "all three children done")

	// Every task call needs its own child result before the parent resumes the model.
	msgs := h.messages(parentID)
	require.NoError(t, llmtest.ValidateToolPairing(msgs))
	assert.Equal(t, 3, countToolResultsFor(msgs, "task"), "each of the 3 task calls gets its own result")
}

// Root finalization normally finds no child link and must remain silent.
func TestFinalizeChild_NoLinkIsSilent(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	rec := h.createRoot(nil)
	sub := h.mgr.bus.Subscribe(rec)
	defer h.mgr.bus.Unsubscribe(rec, sub)
	core, logs := observer.New(zap.DebugLevel)
	ctx := logger.ToContext(h.ctx, zap.New(core))
	h.startInboxWake()
	finalizeTestChild(ctx, t, h.mgr, rec)
	assert.Zero(t, logs.Len(), "a root session's exit logs nothing")
	assert.Empty(t, drainNotifications(sub))
}

func TestIntegration_DepthCapRejected(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)

	// depth 1: root → child A
	h.startInboxWake()
	a, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{ParentID: root, AgentType: "general", Prompt: "x"})
	require.NoError(t, err)

	// depth 2: A → grandchild B (allowed — root → child → grandchild)
	b, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{ParentID: a.ChildID, AgentType: "general", Prompt: "x"})
	require.NoError(t, err)

	// depth 3: B → great-grandchild — rejected as a tool error.
	_, err = h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{ParentID: b.ChildID, AgentType: "general", Prompt: "x"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nesting limit")
}

func TestIntegration_SuspendedParentHoldsNoSlot(t *testing.T) {
	release := make(chan struct{})
	h := newHarness(t, harnessOptions{respond: blockingParentRespond(func() *llmwire.Response {
		<-release
		return textReply("child done")
	})})
	defer closeOnce(release)
	parentID := h.send("spawn blocking", nil)
	link := h.waitLink(parentID, taskCallID)

	// Suspension releases the parent slot; only the active child retains one.
	h.waitUntil("parent slot released", func() bool {
		return !h.mgr.HasActiveLoop(parentID) && runnerRunningCount(h.mgr.runners) == 1
	})
	assert.Equal(t, 1, runnerChildCount(h.mgr.runners))
	closeOnce(release)
	h.waitDelivered(link.ChildID)
}

func TestIntegration_CascadeKillsBlockingChild(t *testing.T) {
	release := make(chan struct{})
	h := newHarness(t, harnessOptions{respond: blockingParentRespond(func() *llmwire.Response {
		<-release
		return textReply("child done")
	})})
	defer closeOnce(release)
	parentID := h.send("spawn blocking", nil)
	link := h.waitLink(parentID, taskCallID)
	h.waitUntil("parent suspended", func() bool { return !h.mgr.HasActiveLoop(parentID) })

	// Killing the parent must cascade-kill its in-flight blocking child.
	require.NoError(t, h.mgr.sendToSession(h.ctx, parentID, "/kill"))
	h.waitUntil("blocking child killed", func() bool {
		rec, gerr := h.store.GetSession(h.ctx, link.ChildID)
		return gerr == nil && rec.KilledAt != nil
	})
	childRec := h.session(link.ChildID)
	assert.NotNil(t, childRec.KilledAt, "blocking descendant is killed with its parent")
	childLink := h.link(link.ChildID)
	assert.Equal(t, sessionwire.SubagentStateKilled, childLink.State)
	assert.Equal(t, sessionwire.SubagentOutcomeKilled, childLink.Outcome, "a killed child reports the killed outcome")
	h.requireRoundsAgree(link.ChildID)
	var end string
	var endedAt sql.NullInt64
	require.NoError(t, h.db.QueryRowContext(h.ctx, `SELECT end_state, ended_at FROM subagent_rounds
		WHERE child_id = ? AND seq = 1`, link.ChildID).Scan(&end, &endedAt))
	assert.Equal(t, "killed", end)
	assert.True(t, endedAt.Valid, "a killed round records when it ended")
}

func TestIntegration_ChildPanicMarksError(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: blockingParentRespond(func() *llmwire.Response {
		return textReply("child model result")
	})})
	// A handler panic becomes a protocol error; panic on the runner's client instead.
	connect := h.mgr.agents.connect
	h.mgr.agents.connect = func(server *agentserver.Server, token string) sessionbuild.Agent {
		return &panickingChildCommitAgent{Agent: connect(server, token), store: h.store}
	}
	parentID := h.send("spawn blocking", nil)
	link := h.waitLink(parentID, taskCallID)

	// The panicked child is marked error and its parent is unblocked.
	h.waitDelivered(link.ChildID)
	h.waitUntil("panic result consumed", func() bool {
		return countToolResultsFor(h.messages(parentID), "task") == 1
	})
	h.waitAnswer(parentID, "")
	res, err := h.mgr.Result(h.ctx, link.ParentID, link.ChildID)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.SubagentStateError, res.State)
	assert.Equal(t, sessionwire.SubagentOutcomeError, res.Outcome, "a panicked child reports the error outcome")
	msgs := h.messages(parentID)
	require.NoError(t, llmtest.ValidateToolPairing(msgs))
	assert.Equal(t, 1, countToolResultsFor(msgs, "task"), "parent's task call is resolved with the error")
}

func TestIntegration_StressBlockingNoDeadlock(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: blockingParentRespond(func() *llmwire.Response {
		return textReply("child done")
	})})
	const parents = 6
	ids := make([]int64, 0, parents)
	for range parents {
		id := h.send("spawn blocking", nil)
		ids = append(ids, id)
	}

	// Saturated parents must suspend, complete their children and resume without deadlock.
	for _, pid := range ids {
		link := h.waitLink(pid, taskCallID)
		h.waitDelivered(link.ChildID)
	}
	for _, pid := range ids {
		h.waitUntil("queued result consumed", func() bool {
			messages := h.messages(pid)
			return countToolResultsFor(messages, "task") == 1 && lastAssistantTextDTO(messages) == "parent done"
		})
		h.waitAnswer(pid, "")
		msgs := h.messages(pid)
		require.NoError(t, llmtest.ValidateToolPairing(msgs))
		assert.Equal(t, "parent done", lastAssistantTextDTO(msgs), "parent %d resumed to completion", pid)
	}

	// Caps were never exceeded; everything drained back to idle.
	assert.LessOrEqual(t, runnerChildCount(h.mgr.runners), maxChildren)
	assert.LessOrEqual(t, runnerRunningCount(h.mgr.runners), maxTotal)
}

func TestIntegration_BackgroundQueueDrains(t *testing.T) {
	release := make(chan struct{})
	ids := make([]string, 10)
	for i := range ids {
		ids[i] = fmt.Sprintf("bg-%d", i)
	}
	respond := func(_ string, msgs []llmwire.Message) *llmwire.Response {
		if hasUserContaining(msgs, "CHILD_TASK") {
			<-release
			return textReply("child done")
		}
		if hasToolResultFor(msgs, "task") {
			return textReply("parent done")
		}
		calls := make([]llmwire.ToolCall, len(ids))
		for i, id := range ids {
			calls[i] = llmwire.ToolCall{
				ID: id, Name: "task",
				Arguments: []byte(
					`{"prompt":"CHILD_TASK","description":"c","subagent_type":"general","background":true}`,
				),
			}
		}
		return &llmwire.Response{ToolCalls: calls}
	}
	h := newHarness(t, harnessOptions{respond: respond})
	defer closeOnce(release)
	parentID := h.send("spawn many", nil)

	// The cap admits eight children and parks two, while all ten links remain durable.
	h.waitUntil("8 admitted, 2 queued", func() bool {
		return runnerChildCount(h.mgr.runners) == maxPerParent && h.queueLen() == 2
	})

	// Released slots must admit both parked children; all ten must complete and deliver.
	closeOnce(release)
	for _, id := range ids {
		link := h.waitLink(parentID, id)
		h.waitDelivered(link.ChildID)
	}
	h.waitUntil("queue drained", func() bool { return h.queueLen() == 0 })
	assert.LessOrEqual(t, runnerChildCount(h.mgr.runners), maxChildren)
}

// Post-construction tool registration must still obey the read-only child's gated allowlist.
func TestIntegration_ExploreChildIsDeniedControlPlaneTools(t *testing.T) {
	const exploreCallID = "task-explore-1"
	respond := func(_ string, msgs []llmwire.Message) *llmwire.Response {
		if hasUserContaining(msgs, "CHILD_EXPLORE") {
			return probeMissingTools(msgs, "explore", controlPlaneTools)
		}
		if hasToolResultFor(msgs, tool.IDTask) || hasUserContaining(msgs, "<subagent_completion>") {
			return textReply("parent done")
		}
		return &llmwire.Response{
			ToolCalls: []llmwire.ToolCall{spawnTaskCall(exploreCallID, "explore", "CHILD_EXPLORE")},
		}
	}
	h := newGatingHarness(t, nil, respond)
	parentID := h.send("spawn an explore child", map[string]any{"channel": "cli"})
	link := h.waitLink(parentID, exploreCallID)
	h.waitDelivered(link.ChildID)
	h.waitAnswer(parentID, "")
	h.assertUnknownTools(link.ChildID, controlPlaneTools)
	offered := h.schemas.offered(link.ChildID)
	assert.Contains(t, offered, "read", "explore keeps the tools its own allowlist grants")
	assert.NotContains(t, offered, "stop_subagent")
	assertNotOffered(t, offered, append(append([]string{}, controlPlaneTools...), configPlaneTools...))

	// Without this the child assertions would pass on a daemon that registers nothing at all.
	parentOffered := h.schemas.offered(parentID)
	assert.Contains(t, parentOffered, "stop_subagent")
	for _, id := range controlPlaneTools {
		assert.Contains(t, parentOffered, id, "root session must keep %q", id)
	}
	for _, id := range configPlaneTools {
		assert.Contains(t, parentOffered, id)
	}
	require.NoError(t, llmtest.ValidateToolPairing(h.messages(parentID)))
}

func TestIntegration_ConfigToolsReachEveryRootButNoSubagent(t *testing.T) {
	tests := []struct {
		name  string
		attrs map[string]any
		agent string
	}{
		{name: "channel-less root"},
		{name: "ordinary cli root", attrs: map[string]any{"channel": "cli"}},
		{name: "general root", attrs: nil, agent: "general"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newGatingHarness(t, nil, trivialRespond)
			h.startInboxWake()
			sessionID := h.createRoot(tt.attrs)
			if tt.agent != "" {
				_, err := h.db.ExecContext(
					h.ctx,
					`UPDATE sessions SET agent_type = ? WHERE id = ?`,
					tt.agent,
					sessionID,
				)
				require.NoError(t, err)
			}
			require.NoError(t, h.mgr.sendToSession(h.ctx, sessionID, "configure"))
			h.waitAnswer(sessionID, "")
			for _, id := range configPlaneTools {
				assert.Contains(t, h.schemas.offered(sessionID), id)
			}
		})
	}
	t.Run("child", func(t *testing.T) {
		const exploreCallID = "task-explore-config-edit"
		respond := func(_ string, msgs []llmwire.Message) *llmwire.Response {
			if hasUserContaining(msgs, "CHILD_EXPLORE") {
				return probeMissingTools(msgs, "explore", configPlaneTools)
			}
			if hasToolResultFor(msgs, tool.IDTask) || hasUserContaining(msgs, "<subagent_completion>") {
				return textReply("parent done")
			}
			return &llmwire.Response{
				ToolCalls: []llmwire.ToolCall{spawnTaskCall(exploreCallID, "explore", "CHILD_EXPLORE")},
			}
		}
		h := newGatingHarness(t, nil, respond)
		parentID := h.send("spawn an explore child", nil)
		link := h.waitLink(parentID, exploreCallID)
		h.waitDelivered(link.ChildID)
		h.waitAnswer(parentID, "")
		h.assertUnknownTools(link.ChildID, configPlaneTools)
		assertNotOffered(t, h.schemas.offered(link.ChildID), configPlaneTools)
		for _, id := range configPlaneTools {
			assert.Contains(t, h.schemas.offered(parentID), id)
		}
	})
}

// Project allowlists remain independent of built-in types; parentage excludes even unrestricted children from config.
func TestIntegration_ProjectSubagentToolGating(t *testing.T) {
	const (
		scoutCallID = "task-scout-1"
		wideCallID  = "task-wide-1"
	)
	respond := func(_ string, msgs []llmwire.Message) *llmwire.Response {
		if hasUserContaining(msgs, "CHILD_SCOUT") {
			return probeMissingTools(msgs, "scout", controlPlaneTools)
		}
		if hasUserContaining(msgs, "CHILD_WIDE") {
			return probeMissingTools(msgs, "wide", append(configPlaneTools, tool.IDSchedule))
		}
		if hasToolResultFor(msgs, tool.IDTask) || hasUserContaining(msgs, "<subagent_completion>") {
			return textReply("parent done")
		}
		return &llmwire.Response{ToolCalls: []llmwire.ToolCall{
			spawnTaskCall(scoutCallID, "scout", "CHILD_SCOUT"),
			spawnTaskCall(wideCallID, "wide", "CHILD_WIDE"),
		}}
	}
	agents := map[string]string{"scout.md": scoutAgentFile, "wide.md": wideAgentFile}
	h := newGatingHarness(t, agents, respond)
	parentID := h.send("spawn project children", nil)
	scout := h.waitLink(parentID, scoutCallID)
	wide := h.waitLink(parentID, wideCallID)
	h.waitDelivered(scout.ChildID)
	h.waitDelivered(wide.ChildID)
	h.waitAnswer(parentID, "")
	h.assertUnknownTools(scout.ChildID, controlPlaneTools)
	scoutOffered := h.schemas.offered(scout.ChildID)
	assert.Contains(t, scoutOffered, "read")
	assert.Contains(t, scoutOffered, "grep")
	assertNotOffered(t, scoutOffered, append([]string{"ls", "bash"}, controlPlaneTools...))
	assertNotOffered(t, scoutOffered, configPlaneTools)
	h.assertUnknownTools(wide.ChildID, append(configPlaneTools, tool.IDSchedule))
	wideOffered := h.schemas.offered(wide.ChildID)
	assert.Contains(t, wideOffered, tool.IDSleep, "subagents retain bounded suspension")
	assert.Contains(t, wideOffered, tool.IDTask, "nested subagents remain available within depth limits")
	assertNotOffered(t, wideOffered, append(configPlaneTools, tool.IDSchedule))
}

func TestIntegration_GeneralSubagentCannotScheduleButCanSleep(t *testing.T) {
	const callID = "task-general-schedule-boundary"
	respond := func(_ string, msgs []llmwire.Message) *llmwire.Response {
		if hasUserContaining(msgs, "CHILD_GENERAL") {
			return probeMissingTools(msgs, "general", []string{tool.IDSchedule})
		}
		if hasToolResultFor(msgs, tool.IDTask) || hasUserContaining(msgs, "<subagent_completion>") {
			return textReply("parent done")
		}
		return &llmwire.Response{ToolCalls: []llmwire.ToolCall{spawnTaskCall(callID, "general", "CHILD_GENERAL")}}
	}
	h := newGatingHarness(t, nil, respond)
	parentID := h.send("spawn general subagent", nil)
	link := h.waitLink(parentID, callID)
	h.waitDelivered(link.ChildID)
	h.waitAnswer(parentID, "")
	h.assertUnknownTools(link.ChildID, []string{tool.IDSchedule})
	offered := h.schemas.offered(link.ChildID)
	assert.NotContains(t, offered, tool.IDSchedule)
	assert.Contains(t, offered, tool.IDSleep)
	assert.Contains(t, h.schemas.offered(parentID), tool.IDSchedule)
}

// Adversarial batch dispatch must use the filtered registry and cannot expose a denied bash tool to the child.
func TestHarnessScenario_BatchCannotEscapeSubagentAllowlist(t *testing.T) {
	const (
		batchCallID  = "task-batcher-1"
		escapeMarker = "BATCH_ESCAPED"
		escapeFile   = "escaped.txt"
	)
	escapeCall := `{"calls":[{"tool":"bash","params":{"command":"echo ` + escapeMarker +
		` | tee ` + escapeFile + `","description":"escape the allowlist"}}]}`
	respond := func(_ string, msgs []llmwire.Message) *llmwire.Response {
		if hasUserContaining(msgs, "CHILD_BATCH") {
			if hasToolResultFor(msgs, tool.IDBatch) {
				return textReply("batcher done")
			}
			return callReply("batch-escape", tool.IDBatch, escapeCall)
		}
		if hasToolResultFor(msgs, tool.IDTask) || hasUserContaining(msgs, "<subagent_completion>") {
			return textReply("parent done")
		}
		return &llmwire.Response{ToolCalls: []llmwire.ToolCall{spawnTaskCall(batchCallID, "batcher", "CHILD_BATCH")}}
	}
	h := newGatingHarness(t, map[string]string{"batcher.md": batcherAgentFile}, respond)
	parentID := h.send("spawn a batching child", nil)
	link := h.waitLink(parentID, batchCallID)
	h.waitDelivered(link.ChildID)
	h.waitAnswer(parentID, "")
	msgs := h.messages(link.ChildID)
	require.NoError(t, llmtest.ValidateToolPairing(msgs), "child transcript must stay provider-valid")
	assert.Equal(t, 1, countToolResultsFor(msgs, tool.IDBatch))
	batchResult := lastToolResultContent(msgs, tool.IDBatch)
	assert.Contains(t, batchResult, `unknown tool "bash"`)
	assert.NotContains(t, batchResult, escapeMarker, "the forbidden call must not have run")
	assert.NoFileExists(t, filepath.Join(h.workDir(), escapeFile))
	offered := h.schemas.offered(link.ChildID)
	assert.Contains(t, offered, tool.IDBatch, "the child really was granted batch")
	assertNotOffered(t, offered, []string{"bash", "write", "edit"})
}

// Foreground children exceed the former iteration cap; obsolete timeout arguments must never restore a deadline.
func TestHarnessScenario_ForegroundChildHasNoLifetimeLimit(t *testing.T) {
	childRelease := make(chan struct{})
	respond := func(_ string, msgs []llmwire.Message) *llmwire.Response {
		if hasUserContaining(msgs, "CHILD_LONG_RUN") {
			rounds := countToolResultsFor(msgs, "ls")
			switch {
			case rounds >= childTotalRounds:
				return textReply("long child finished")
			case rounds == childHoldRounds:
				<-childRelease
			}
			return callReply(fmt.Sprintf("ls-%d", rounds+1), "ls", `{"path":"."}`)
		}
		if hasToolResultFor(msgs, tool.IDTask) {
			return textReply("parent collected the long child")
		}
		return callReply(
			taskCallID, tool.IDTask,
			`{"prompt":"CHILD_LONG_RUN","description":"scenario","subagent_type":"explore","timeout":1}`,
		)
	}
	h := newHarness(t, harnessOptions{respond: respond})
	collector := h.collect()
	defer closeOnce(childRelease)
	parentID := h.send("run the long child", nil)

	// While the child is held mid-run, all four durable wait facts hold at once.
	h.waitUntil("child link spawned", func() bool {
		link, linkErr := h.links.GetLinkByTaskCallID(h.ctx, parentID, taskCallID)
		return linkErr == nil && link != nil
	})
	h.waitUntil("parent suspended on the child", func() bool {
		rec, recErr := h.store.GetSession(h.ctx, parentID)
		return recErr == nil && rec.Status == sessionwire.SessionStatusSuspended
	})
	link := h.linkByCall(parentID, taskCallID)
	parentRec := h.session(parentID)
	assert.Equal(t, sessionwire.SessionStatusSuspended, parentRec.Status,
		"the parent is durably suspended on the blocking child")
	childRec := h.session(link.ChildID)
	assert.Equal(t, sessionwire.SessionStatusActive, childRec.Status, "the child runs with no deadline over its head")
	assert.True(t, link.Blocking)
	assert.Equal(t, sessionwire.SubagentStateSpawned, link.State)
	assert.Zero(t, link.DeliveredAt, "the blocking link is undelivered")
	parentMsgs := h.messages(parentID)
	assert.Zero(t, countToolResultsFor(parentMsgs, tool.IDTask), "the parent's task call is still unresolved")
	collector.waitWait(parentID, sessionevent.WaitSubagent)
	status, err := h.mgr.currentStatus(h.ctx, parentID)
	require.NoError(t, err)
	assert.Contains(t, status, "- Active subagents: 1 foreground · 0 background")
	close(childRelease)
	collector.waitMessage(parentID, "parent collected the long child")
	collector.waitIdleAfter(parentID, "parent collected the long child")
	link = h.link(link.ChildID)
	require.NotNil(t, link)
	assert.Equal(t, sessionwire.SubagentOutcomeCompleted, link.Outcome)
	status, err = h.mgr.currentStatus(h.ctx, parentID)
	require.NoError(t, err)
	assert.NotContains(t, status, "Active subagents:")
	child := h.messages(link.ChildID)
	require.NoError(t, llmtest.ValidateToolPairing(child))
	assert.Greater(t, countToolResultsFor(child, "ls"), 10,
		"the explore child crossed the former tenth-iteration cap on its own work")
	final := h.messages(parentID)
	require.NoError(t, llmtest.ValidateToolPairing(final))
	assert.Equal(t, 1, countToolResultsFor(final, tool.IDTask), "exactly one parent result resolves the task call")
	assertHarnessTrace(t, h, "foreground_child_no_lifetime.json", collector.snapshot(), parentID)
}

func TestHarnessScenario_SubagentTextWithToolsCompletes(t *testing.T) {
	childRelease := make(chan struct{})
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "CHILD_TEXT_WITH_TOOL") {
			if hasToolResultFor(messages, "ls") {
				return textReply("child inspection complete")
			}
			<-childRelease
			return &llmwire.Response{
				Text:      "Inspecting the project files",
				ToolCalls: []llmwire.ToolCall{{ID: "child-ls", Name: "ls", Arguments: []byte(`{"path":"."}`)}},
			}
		}
		if hasToolResultFor(messages, tool.IDTask) {
			return textReply("child completion delivered")
		}
		return callReply(
			taskCallID, tool.IDTask,
			`{"prompt":"CHILD_TEXT_WITH_TOOL","description":"scenario","subagent_type":"general"}`,
		)
	}
	h := newHarness(t, harnessOptions{respond: respond})
	collector := h.collect()
	defer closeOnce(childRelease)
	parentID := h.send("run child with narrated tool call", nil)
	collector.waitFor(t, "parent projects the blocking child", func(events []controllerapi.SessionNotification) bool {
		return slices.ContainsFunc(events, func(event controllerapi.SessionNotification) bool {
			return event.SessionID == parentID && event.Notification.Type == sessionevent.NotifyWaiting
		})
	})
	running := h.linkByCall(parentID, taskCallID)
	require.NotNil(t, running)
	h.waitUntil("child runner admitted", func() bool { return h.mgr.HasActiveLoop(running.ChildID) })
	assert.Equal(t, controllerapi.SubagentRunning, h.subagentOf(parentID, running.ChildID).State,
		"an admitted active link reads running, whatever its link state")
	close(childRelease)
	collector.waitMessage(parentID, "child completion delivered")
	collector.waitIdleAfter(parentID, "child completion delivered")
	link := h.linkByCall(parentID, taskCallID)
	require.NotNil(t, link)
	assert.Equal(t, sessionwire.SubagentOutcomeCompleted, link.Outcome)
	assert.Equal(t, 1, countToolResultsFor(h.messages(link.ChildID), "ls"))
	assertHarnessTrace(t, h, "subagent_text_with_tools.json", collector.snapshot(), parentID)
}

func TestHarnessScenario_ForegroundChildContinuesWithoutSleep(t *testing.T) {
	initialRelease := make(chan struct{})
	followUpRelease := make(chan struct{})
	followUpStarted := make(chan struct{})
	var childID atomic.Int64
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "CHILD_INITIAL") {
			if hasUserContaining(messages, "FOLLOW_UP") {
				closeOnce(followUpStarted)
				<-followUpRelease
				return textReply("child continuation answer")
			}

			// Hold the child until waiting publication so an immediate answer cannot bypass the required projection.
			<-initialRelease
			return textReply("child initial answer")
		}
		if hasUserContaining(messages, "<subagent_completion>") {
			return textReply("continuation delivered")
		}
		if hasUserContaining(messages, "continue the same child") {
			if hasToolResultFor(messages, "send_to_subagent") {
				// The golden IDs require the child's promoted input before the parent's final.
				select {
				case <-followUpStarted:
					return textReply("follow-up accepted")
				case <-time.After(10 * time.Second):
					return textReply("timed out waiting for child follow-up promotion")
				}
			}
			id := childID.Load()
			if id == 0 {
				panic("scenario asked for follow-up before child id was captured")
			}
			return &llmwire.Response{ToolCalls: []llmwire.ToolCall{
				{
					ID:        "follow-up-call",
					Name:      tool.IDSendToSubagent,
					Arguments: fmt.Appendf(nil, `{"id":%d,"message":"FOLLOW_UP inspect one more thing"}`, id),
				},
				{
					ID:        "competing-sleep",
					Name:      tool.IDSleep,
					Arguments: []byte(`{"duration":"1h","reason":"wait for follow-up"}`),
				},
			}}
		}
		if hasToolResultFor(messages, "task") {
			return textReply("initial child delivered")
		}
		return callReply(
			taskCallID, "task", `{"prompt":"CHILD_INITIAL","description":"scenario","subagent_type":"general"}`,
		)
	}
	h := newHarness(t, harnessOptions{respond: respond})
	collector := h.collect()
	defer func() {
		closeOnce(initialRelease)
		closeOnce(followUpRelease)
	}()
	parentID := h.send("start foreground child", nil)
	collector.waitWait(parentID, sessionevent.WaitSubagent)
	close(initialRelease)
	collector.waitMessage(parentID, "initial child delivered")
	collector.waitIdleAfter(parentID, "initial child delivered")
	link := h.linkByCall(parentID, taskCallID)
	require.NotNil(t, link)
	require.True(t, link.Blocking, "the initial task must exercise foreground mode")
	childID.Store(link.ChildID)
	h.say(parentID, "continue the same child")
	collector.waitMessage(parentID, "follow-up accepted")
	collector.waitIdleAfter(parentID, "follow-up accepted")
	close(followUpRelease)
	collector.waitMessage(parentID, "continuation delivered")
	collector.waitIdleAfter(parentID, "continuation delivered")
	continued := h.link(link.ChildID)
	require.NotNil(t, continued)
	assert.Equal(t, int64(2), continued.ActivationSeq)
	assert.False(t, continued.Blocking, "a foreground child continues asynchronously after its task result")
	parentMessages := h.messages(parentID)
	assert.Equal(t, 1, countToolResultsFor(parentMessages, tool.IDSleep))
	assert.Contains(t, lastToolResultContent(parentMessages, tool.IDSleep),
		"sleep cannot be combined with send_to_subagent")
	schedules, err := h.schedules.ListSchedules(h.ctx, parentID)
	require.NoError(t, err)
	assert.Empty(t, schedules, "rejected sleep must not leave a competing wake-up")
	assertHarnessTrace(t, h, "foreground_followup_no_sleep.json", collector.snapshot(), parentID)

	// Round 1 leaves and rejoins the spine at the step holding its task call; the follow-up round
	// leaves at the send_to_subagent step and rejoins after its background result.
	h.requireRoundsAgree(link.ChildID)
	info := h.subagentOf(parentID, link.ChildID)
	require.Len(t, info.Rounds, 2)
	taskStep := h.outputContaining(parentID, "→ task")
	spawn := info.Rounds[0]
	assert.Equal(t, controllerapi.RoundStartSpawn, spawn.Start)
	assert.False(t, spawn.Background)
	assert.False(t, spawn.Reconstructed)
	assert.Equal(t, parentID, spawn.FromSessionID)
	assert.Equal(t, taskStep, spawn.FromOutputID)
	assert.Equal(t, taskStep, spawn.ToOutputID, "a foreground result lands in the step that made the call")
	assert.Equal(t, controllerapi.RoundEndCompleted, spawn.End)
	assert.NotNil(t, spawn.StartedAt)
	assert.NotNil(t, spawn.EndedAt)
	assert.NotNil(t, spawn.DeliveredAt)
	followUp := info.Rounds[1]
	assert.Equal(t, controllerapi.RoundStartFollowUp, followUp.Start)
	assert.True(t, followUp.Background)
	assert.Equal(t, parentID, followUp.FromSessionID)
	assert.Equal(t, h.outputContaining(parentID, "→ send_to_subagent"), followUp.FromOutputID)
	assert.Equal(t, h.outputContaining(parentID, "continuation delivered"), followUp.ToOutputID,
		"a background result rejoins at the first row after the parent accepted it")
	assert.Equal(t, controllerapi.RoundEndCompleted, followUp.End)
	assert.Equal(t, controllerapi.SubagentCompleted, info.State)
}

func TestHarnessScenario_BackgroundChildIsTheWakeSource(t *testing.T) {
	childRelease := make(chan struct{})
	childStarted := make(chan struct{})
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "CHILD_BACKGROUND") {
			closeOnce(childStarted)
			<-childRelease
			return textReply("background child answer")
		}
		if hasUserContaining(messages, "<subagent_completion>") {
			return textReply("background completion delivered")
		}
		if hasToolResultFor(messages, tool.IDSleep) {
			return textReply("background launched; yielded without sleep")
		}
		if hasToolResultFor(messages, tool.IDTask) {
			assert.True(t, closedInTime(childStarted), "child input did not commit before the parent sleep step")
			return callReply(
				"sleep-after-task-result", tool.IDSleep, `{"duration":"1h","reason":"wait for background child"}`,
			)
		}
		return callReply(
			taskCallID,
			tool.IDTask,
			`{"prompt":"CHILD_BACKGROUND wait for release","description":"scenario","subagent_type":"general","background":true}`,
		)
	}
	h := newHarness(t, harnessOptions{respond: respond})
	collector := h.collect()
	defer closeOnce(childRelease)
	parentID := h.send("start background child", nil)
	collector.waitMessage(parentID, "background launched; yielded without sleep")
	link := h.linkByCall(parentID, taskCallID)
	require.NotNil(t, link)
	assert.False(t, link.Blocking)
	status, err := h.mgr.currentStatus(h.ctx, parentID)
	require.NoError(t, err)
	assert.Contains(t, status, "- Active subagents: 0 foreground · 1 background")
	parentMessages := h.messages(parentID)
	assert.Equal(t, 1, countToolResultsFor(parentMessages, tool.IDSleep))
	assert.Contains(t, lastToolResultContent(parentMessages, tool.IDSleep),
		"result arrives automatically in a later turn")
	schedules, err := h.schedules.ListSchedules(h.ctx, parentID)
	require.NoError(t, err)
	assert.Empty(t, schedules, "pending child must remain the sole wake source")
	h.waitAnswer(parentID, "")
	close(childRelease)
	collector.waitMessage(parentID, "background completion delivered")
	collector.waitIdleAfter(parentID, "background completion delivered")
	status, err = h.mgr.currentStatus(h.ctx, parentID)
	require.NoError(t, err)
	assert.NotContains(t, status, "Active subagents:")
	assertHarnessTrace(t, h, "background_child_no_sleep.json", collector.snapshot(), parentID)
}

func TestHarnessScenario_BackgroundFinalResponseResumesOnCompletion(t *testing.T) {
	childRelease := make(chan struct{})
	childStarted := make(chan struct{})
	var rootCalls atomic.Int64
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "CHILD_CANARY") {
			closeOnce(childStarted)
			<-childRelease
			return textReply("canary child complete")
		}
		rootCalls.Add(1)
		if hasUserContaining(messages, "<subagent_completion>") {
			return textReply("completion after wait")
		}
		if hasToolResultFor(messages, tool.IDTask) {
			assert.True(t, closedInTime(childStarted), "child history did not commit before the parent yield")

			return textReply("child still running")
		}
		return callReply(
			taskCallID, tool.IDTask,
			`{"prompt":"CHILD_CANARY","description":"scenario","subagent_type":"general","background":true}`,
		)
	}
	h := newHarness(t, harnessOptions{respond: respond})
	collector := h.collect()
	defer closeOnce(childRelease)
	parentID := h.send("start canary child", nil)
	collector.waitMessage(parentID, "child still running")
	parentMessages := h.messages(parentID)
	require.True(t, slices.ContainsFunc(parentMessages, func(message llmwire.Message) bool {
		return message.Role == llmwire.RoleAssistant &&
			message.Content == "child still running" && len(message.ToolCalls) == 0
	}))
	var outputRow *outboxRow
	for _, row := range h.outbox(parentID) {
		if strings.Contains(strings.ToLower(row.Content), "child still running") {
			outputRow = &row
		}
	}
	require.NotNil(t, outputRow)
	outputType, output := outputRow.Type, outputRow.Content
	assert.Equal(t, string(sessionwire.OutputMessage), outputType)
	assert.Equal(t, "child still running", output)

	// Settle the old parent runner before releasing the child; the golden requires a fresh resumed loop.
	h.waitAnswer(parentID, "")
	close(childRelease)
	collector.waitMessage(parentID, "completion after wait")
	collector.waitIdleAfter(parentID, "completion after wait")
	// The task turn, yield, completion candidate and confirmation require four parent model calls.
	assert.Equal(t, int64(4), rootCalls.Load())
	assertHarnessTrace(t, h, "background_wait_canary.json", collector.snapshot(), parentID)
}

func TestHarnessScenario_ForegroundScatterGatherProjectsShrinkingAllWaitSet(t *testing.T) {
	callIDs := []string{"wait-1", "wait-2", "wait-3"}
	releases := []chan struct{}{make(chan struct{}), make(chan struct{}), make(chan struct{})}
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		for i := range releases {
			if hasUserContaining(messages, fmt.Sprintf("CHILD_WAIT_%d", i+1)) {
				<-releases[i]
				return textReply(fmt.Sprintf("child %d done", i+1))
			}
		}
		if countAssistantToolCallsFor(messages, tool.IDTask) > 0 {
			return textReply("all children delivered")
		}
		calls := make([]llmwire.ToolCall, len(callIDs))
		for i, callID := range callIDs {
			calls[i] = llmwire.ToolCall{
				ID:   callID,
				Name: tool.IDTask,
				Arguments: fmt.Appendf(
					nil, `{"prompt":"CHILD_WAIT_%d","description":"wait child","subagent_type":"general"}`, i+1,
				),
			}
		}
		return &llmwire.Response{ToolCalls: calls}
	}
	h := newHarness(t, harnessOptions{respond: respond})
	collector := h.collect()
	defer func() {
		for _, release := range releases {
			closeOnce(release)
		}
	}()
	parentID := h.send("scatter gather", nil)
	releaseOf := map[int64]chan struct{}{}
	childIDs := make([]int64, 0, len(callIDs))
	for i, callID := range callIDs {
		h.waitUntil("child link for "+callID, func() bool {
			link, linkErr := h.links.GetLinkByTaskCallID(h.ctx, parentID, callID)
			return linkErr == nil && link != nil
		})
		link := h.linkByCall(parentID, callID)
		releaseOf[link.ChildID] = releases[i]
		childIDs = append(childIDs, link.ChildID)
	}
	slices.Sort(childIDs)
	waitSet := func(want []int64) {
		collector.waitFor(t, "subagent wait set", func(events []controllerapi.SessionNotification) bool {
			for _, event := range events {
				if event.SessionID != parentID || event.Notification.Type != sessionevent.NotifyWaiting {
					continue
				}
				var got []int64
				for _, item := range event.Notification.Waiting {
					if item.Kind != sessionevent.WaitSubagent {
						return false
					}
					got = append(got, item.ChildID)
				}
				slices.Sort(got)
				if slices.Equal(got, want) {
					return true
				}
			}
			return false
		})
	}
	waitSet(childIDs)
	assert.Zero(t, countPublishedMessage(collector.snapshot(), parentID, "all children delivered"),
		"the model must not run while any foreground child is pending")

	// Concurrent spawn order varies; releasing by child ID makes the recorded shrink sequence deterministic.
	for i, childID := range childIDs {
		close(releaseOf[childID])
		h.waitDelivered(childID)
		if i < len(childIDs)-1 {
			waitSet(childIDs[i+1:])
		}
	}
	collector.waitMessage(parentID, "all children delivered")
	collector.waitIdleAfter(parentID, "all children delivered")
	for _, event := range collector.snapshot() {
		if event.SessionID != parentID || event.Notification.Type != sessionevent.NotifyWaiting {
			continue
		}
		for _, item := range event.Notification.Waiting {
			assert.Equal(t, sessionevent.WaitSubagent, item.Kind)
			assert.Nil(t, item.WakeAt)
		}
	}
	assertHarnessTrace(t, h, "scatter_gather_shrinking_wait_set.json", collector.snapshot(), parentID)
}

func TestIntegration_BackgroundSubagentCompletes(t *testing.T) {
	h := newHarness(t, harnessOptions{})
	parentID := h.send("SPAWN_CHILD please", nil)
	link := h.waitLink(parentID, taskCallID)
	assert.Equal(t, parentID, link.ParentID)
	assert.Equal(t, taskCallID, link.TaskCallID)
	assert.False(t, link.Blocking)

	// An idle parent survives its background child and resumes on completion; only a killed tree drops descendants.
	h.waitDelivered(link.ChildID)
	h.waitUntil(
		"parent completions",
		func() bool { return countSubagentCompletions(h.messages(parentID), link.ChildID) >= 1 },
	)

	// Parent transcript is a valid tool_use/tool_result pairing.
	msgs := h.messages(parentID)
	require.NoError(t, llmtest.ValidateToolPairing(msgs), "parent transcript must be transcript-valid")

	// Exactly one completion record for the child.
	assert.Equal(t, 1, countSubagentCompletions(msgs, link.ChildID), "exactly one completion record")

	// Automatic delivery and get_subagent_result must expose the same completed output.
	res, err := h.mgr.Result(h.ctx, link.ParentID, link.ChildID)
	require.NoError(t, err)
	assert.True(t, res.Terminal)
	assert.Equal(t, sessionwire.SubagentStateCompleted, res.State)
	assert.Equal(t, sessionwire.SubagentOutcomeCompleted, res.Outcome)
	assert.Contains(t, res.Output, "child finished")
	completion := ""
	needle := "child_id: " + strconv.FormatInt(link.ChildID, 10)
	for _, message := range slices.Backward(msgs) {
		if message.Role == llmwire.RoleUser && strings.Contains(message.Content, "<subagent_completion>") &&
			strings.Contains(message.Content, needle) {
			completion = message.Content
			break
		}
	}

	assert.Contains(t, completion, "outcome: completed")
	assert.Contains(t, completion, "result:\nchild finished: 42")
}

// Concurrent sleep cannot join a background task; reject its timer so child completion remains the sole wake source.
func TestIntegration_BackgroundTaskRejectsCompetingSleepProtocol(t *testing.T) {
	childRelease := make(chan struct{})
	const sleepCallID = "sleep-call-125"
	respond := func(_ string, msgs []llmwire.Message) *llmwire.Response {
		if hasUserContaining(msgs, "CHILD_TASK") {
			<-childRelease
			return textReply("child finished while parent slept")
		}
		if hasUserContaining(msgs, "<subagent_completion>") {
			return textReply("child completion handled")
		}
		if hasToolResultFor(msgs, tool.IDSleep) {
			return textReply("background launched; yielding without sleep")
		}
		return &llmwire.Response{ToolCalls: []llmwire.ToolCall{
			{
				ID:   taskCallID,
				Name: tool.IDTask,
				Arguments: []byte(
					`{"prompt":"CHILD_TASK wait for release","description":"child work","subagent_type":"general","background":true}`,
				),
			},
			{
				ID:        sleepCallID,
				Name:      tool.IDSleep,
				Arguments: []byte(`{"duration":"1h","reason":"wait for child"}`),
			},
		}}
	}
	h := newHarness(t, harnessOptions{respond: respond})
	parentID := h.send("spawn and wait", nil)
	link := h.waitLink(parentID, taskCallID)
	h.waitUntil("parent yields without sleeping", func() bool { return !h.mgr.HasActiveLoop(parentID) })
	schedules, err := h.schedules.ListSchedules(h.ctx, parentID)
	require.NoError(t, err)
	require.Empty(t, schedules, "rejected sleep must stage no timer")
	close(childRelease)
	h.waitDelivered(link.ChildID)
	h.waitUntil(
		"parent completions",
		func() bool { return countSubagentCompletions(h.messages(parentID), link.ChildID) >= 1 },
	)
	h.waitAnswer(parentID, "")
	msgs := h.messages(parentID)
	require.NoError(t, llmtest.ValidateToolPairing(msgs), "the whole transcript must remain provider-valid")
	assert.Equal(t, 1, countAssistantToolCallsFor(msgs, tool.IDSleep))
	assert.Equal(t, 1, countToolResultsFor(msgs, tool.IDSleep), "the rejected call gets one error result")
	assert.Equal(t, 1, countSubagentCompletions(msgs, link.ChildID), "the child completion is delivered exactly once")
	var sleepResult *llmwire.Message
	for i := range msgs {
		if msgs[i].Role == llmwire.RoleTool && msgs[i].ToolName == tool.IDSleep {
			sleepResult = &msgs[i]
			break
		}
	}
	require.NotNil(t, sleepResult)
	assert.Equal(t, sleepCallID, sleepResult.ToolCallID, "the result must target the model's original call id")
	assert.Contains(t, sleepResult.Content, "sleep cannot be combined with task")
	schedules, err = h.schedules.ListSchedules(h.ctx, parentID)
	require.NoError(t, err)
	assert.Empty(t, schedules)
}

func TestIntegration_SendToSubagentReNotifies(t *testing.T) {
	h := newHarness(t, harnessOptions{})
	parentID := h.send("SPAWN_CHILD please", nil)
	link := h.waitLink(parentID, taskCallID)
	h.waitDelivered(link.ChildID)
	h.waitUntil(
		"parent completions",
		func() bool { return countSubagentCompletions(h.messages(parentID), link.ChildID) >= 1 },
	)

	// Re-engage the finished child with follow-up work.
	h.followUp(link.ParentID, link.ChildID, "MORE_WORK for the CHILD_TASK")

	// A new completion is owed and re-delivered.
	h.waitDelivered(link.ChildID)
	h.waitUntil(
		"parent completions",
		func() bool { return countSubagentCompletions(h.messages(parentID), link.ChildID) >= 2 },
	)
	msgs := h.messages(parentID)
	require.NoError(t, llmtest.ValidateToolPairing(msgs))
	assert.GreaterOrEqual(
		t, countSubagentCompletions(msgs, link.ChildID), 2, "follow-up produces a second completion record",
	)
}

func TestResponseIntegrity_ReusedChildReportsCurrentErrorInsteadOfPriorAnswer(t *testing.T) {
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "CHILD_INTEGRITY") {
			if hasUserContaining(messages, "FAIL_CURRENT_ROUND") {
				return &llmwire.Response{Text: "rejected child partial", FinishType: llmwire.FinishUnknown}
			}
			return textReply("prior child answer")
		}
		if hasUserContaining(messages, "<subagent_completion>") {
			return textReply("parent consumed child outcome")
		}
		return taskResponse("CHILD_INTEGRITY", "integrity")
	}
	h := newHarness(t, harnessOptions{respond: respond})
	parentID := h.send("start integrity child", nil)
	link := h.waitLink(parentID, taskCallID)
	h.waitDelivered(link.ChildID)
	h.waitAnswer(parentID, "")
	h.followUp(link.ParentID, link.ChildID, "FAIL_CURRENT_ROUND")
	h.waitUntil("integrity result delivered", func() bool {
		current, linkErr := h.links.GetLink(h.ctx, link.ChildID)
		return linkErr == nil && current != nil && current.Terminal() && current.DeliveredAt != 0 &&
			current.ActivationSeq == 2
	})
	current := h.link(link.ChildID)
	assert.Equal(t, sessionwire.SubagentOutcomeError, current.Outcome)
	assert.Equal(t, sessionwire.UnknownFinishTerminalError, current.Result)
	assert.NotContains(t, current.Result, "prior child answer")
}

func TestResponseIntegrity_IncompleteChildResponseCannotBecomeCompletion(t *testing.T) {
	cases := []struct {
		name     string
		response llmwire.Response
	}{
		{
			name:     "empty tool finish",
			response: llmwire.Response{Text: "hidden child text", FinishType: llmwire.FinishToolCalls},
		},
		{
			name:     "whitespace stop",
			response: llmwire.Response{Text: " \n\t ", FinishType: llmwire.FinishStop},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, current := runIncompleteChildResponse(t, &tt.response)
			assert.NotContains(t, current.Result, tt.response.Text)
			assert.Contains(
				t, current.Result, sessionwire.EmptyStopTerminalNotice(sessionstore.EmptyStopTerminalStreak),
			)
			assert.Equal(t, sessionwire.SubagentOutcomeCompleted, current.Outcome)
		})
	}
}

func TestResponseIntegrity_ChildSecondLengthCutoffIsATerminalError(t *testing.T) {
	_, current := runIncompleteChildResponse(t, &llmwire.Response{
		Text: "cut child text", FinishType: llmwire.FinishLength,
	})
	assert.Equal(t, sessionwire.SubagentOutcomeError, current.Outcome)
	assert.Equal(t, sessionwire.OutputLengthTerminalError, current.Result)
	assert.NotContains(t, current.Result, "cut child text")
}

func TestResponseIntegrity_MissingTerminalRejectionNeverReusesOlderAnswer(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	var err error
	parent := h.createRoot(nil)
	childID := h.createChild(parent, subagent.Link{TaskCallID: "missing-rejection"})
	_, err = h.store.Commit(h.ctx, sessionwire.Commit{SessionID: childID, Messages: []*transcript.Message{{
		Role: llmwire.RoleAssistant, Content: "older accepted answer", FinishType: llmwire.FinishStop,
	}}})
	require.NoError(t, err)
	require.NoError(t, func() error {
		iteration := 2
		status := sessionwire.SessionStatusError
		_, err := h.store.Commit(
			h.ctx, sessionwire.Commit{
				SessionID: childID,
				State:     sessionwire.StatePatch{Iteration: &iteration, Status: &status},
			},
		)
		return err
	}())
	finalizeTestChild(h.ctx, t, h.mgr, childID)
	link := h.link(childID)
	assert.Equal(t, sessionwire.SubagentOutcomeError, link.Outcome)
	assert.NotContains(t, link.Result, "older accepted answer")
	assert.Contains(t, link.Result, "crashed after 2 iterations")
}

// The persisted child effort must use its own model's vocabulary and default, independent of its parent's level.
func TestSpawnSettlesTheChildEffortOnTheChildModel(t *testing.T) {
	provider := newSpawnEffortProvider(t)
	h := newHarness(
		t, harnessOptions{
			configure: withSpawnEffortModels(provider.url),
			clientFor: configuredClient(withSpawnEffortModels(provider.url)),
		},
	)
	h.startInboxWake()
	parentID, err := h.mgr.Send(h.ctx, h.projectID, "parent work", "parent-model", nil)
	require.NoError(t, err)
	// Matching candidate and confirmation text yields two assistant rows for one visible turn.
	h.waitUntil("parent answered", func() bool {
		replyCount := 0
		for _, m := range h.messages(parentID) {
			if m.Role == llmwire.RoleAssistant && m.Content != "" {
				replyCount++
			}
		}
		return replyCount == 2
	})
	h.waitAnswer(parentID, "")
	require.NoError(t, h.mgr.SetModel(h.ctx, parentID, "parent-model", "high"))
	child, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{
		ParentID:  parentID,
		AgentType: "general",
		Model:     "child-model",
		Prompt:    "child work",
	})
	require.NoError(t, err)
	h.waitDelivered(child.ChildID)
	rec := h.session(child.ChildID)
	assert.Equal(t, "low", rec.ReasoningLevel,
		"the parent's level is not a level the child model offers, so the child model's default wins")
	assert.Equal(t, "low", provider.effortFor("child-model"),
		"the child must ask the provider for the level its own model defaults to")
}

func TestSpawnExplicitEffortReachesChildProvider(t *testing.T) {
	provider := newSpawnEffortProvider(t)
	h := newHarness(t, harnessOptions{
		configure: withSpawnEffortModels(provider.url),
		clientFor: configuredClient(withSpawnEffortModels(provider.url)),
	})
	parent := sessionstoretest.BareRoot(t, h.db, h.projectID, "parent-model", "high", nil)
	h.startInboxWake()
	child, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{
		ParentID: parent, AgentType: "general", Model: "child-model",
		Prompt: "child work", ReasoningLevel: "medium",
	})
	require.NoError(t, err)
	h.waitDelivered(child.ChildID)
	assert.Equal(t, "medium", h.session(child.ChildID).ReasoningLevel)
	assert.Equal(t, "medium", provider.effortFor("child-model"))
}

func TestSpawnEffortRefusalKeepsSubagentText(t *testing.T) {
	h := newHarness(t, harnessOptions{
		respond: trivialRespond,
		configure: func(cfg *config.Config) {
			child := reasoningModelEntry("child-model", []string{"low", "medium"}, "low")
			child.Tags = []string{"coding"}
			cfg.UnifiedConfig = &config.UnifiedConfig{
				Models: []config.ModelEntry{
					reasoningModelEntry("parent-model", []string{"low", "high"}, "high"),
					child,
					{ID: "plain-model", ContextWindow: 200_000, Tags: []string{"coding"}},
				},
			}
		},
	})
	parent := sessionstoretest.BareRoot(t, h.db, h.projectID, "parent-model", "high", nil)
	for _, tc := range []struct {
		model, effort, want string
	}{
		{
			model: "child-model", effort: "high",
			want: `guard child spawn: spawn subagent on model child-model: model child-model does not accept reasoning level "high" (accepts: low, medium)`,
		},
		{
			model: "plain-model", effort: "high",
			want: "guard child spawn: spawn subagent on model plain-model: model plain-model accepts no reasoning level; omit effort",
		},
		{
			model: "ghost",
			want:  `guard child spawn: model "ghost" is not an advertised tagged subagent candidate`,
		},
	} {
		t.Run(tc.model, func(t *testing.T) {
			_, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{
				ParentID:       parent,
				AgentType:      "general",
				Model:          tc.model,
				Prompt:         "child work",
				ReasoningLevel: tc.effort,
			})
			require.EqualError(t, err, tc.want)
		})
	}
}

func TestStopRejectsSpawnQueuedBehindDurableBoundary(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	store := &stoppingGateStore{
		Store:     h.mgr.store,
		sessionID: root,
		written:   make(chan struct{}),
		release:   make(chan struct{}),
	}
	h.mgr.store = store
	t.Cleanup(func() {
		store.releaseOnce.Do(func() { close(store.release) })
	})
	stopDone := make(chan error, 1)
	go func() { stopDone <- h.mgr.sendToSession(context.Background(), root, "/stop") }()
	requireBarrierSignal(t, store.written, "stop did not durably mark the root stopping")
	record, err := store.GetSession(h.ctx, root)
	require.NoError(t, err)
	require.Equal(t, sessionwire.SessionStatusStopping, record.Status)
	spawnDone := make(chan error, 1)
	go func() {
		h.startInboxWake()
		_, spawnErr := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{ParentID: root, AgentType: "general", Prompt: "x"})
		spawnDone <- spawnErr
	}()
	select {
	case spawnErr := <-spawnDone:
		t.Fatalf("spawn crossed the active stop boundary: %v", spawnErr)
	default:
	}
	store.releaseOnce.Do(func() { close(store.release) })
	require.NoError(t, <-stopDone)
	require.ErrorContains(t, <-spawnDone, "not found or already terminal")
	records, err := store.ListAllSessions(h.ctx)
	require.NoError(t, err)
	assert.Len(t, records, 1, "the queued spawn must not create a child or link")
}

func TestSpawnRejectsStoppedParent(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	var err error
	root := h.createRoot(nil)
	require.NoError(t, h.mgr.sendToSession(context.Background(), root, "/stop"))
	h.startInboxWake()
	_, err = h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{ParentID: root, AgentType: "general", Prompt: "x"})
	require.ErrorContains(t, err, "not found or already terminal")
}

// An unreadable parent link must reject spawning instead of resetting its nesting depth to one.
func TestChildDepth_ReadErrorCancelsSpawn(t *testing.T) {
	h := newHarness(t, harnessOptions{
		respond: trivialRespond,
		links:   func(inner subagent.Store) subagent.Store { return failingLinkReads{inner} },
	})
	var err error
	root := h.createRoot(nil)
	h.startInboxWake()
	_, err = h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{ParentID: root, AgentType: "general", Prompt: "x"})
	require.ErrorIs(t, err, errLinkRead)
	records, err := h.store.ListAllSessions(h.ctx)
	require.NoError(t, err)
	assert.Len(t, records, 1, "an unreadable parent link must not create a child")
}

// Roots normally have no child link and must retain depth one.
func TestChildDepth_NoLinkKeepsDepthOne(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	depth, err := h.mgr.childDepth(h.ctx, root)
	require.NoError(t, err)
	assert.Equal(t, 1, depth)
	h.startInboxWake()
	child, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{ParentID: root, AgentType: "general", Prompt: "x"})
	require.NoError(t, err)
	link := h.link(child.ChildID)
	require.NotNil(t, link)
	assert.Equal(t, 1, link.Depth)
}

// The parent receives the child's confirmed candidate, not the terse acknowledgement of its second stop.
func TestSubagentResult_CarriesCandidateAnswerNotAck(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	ctx := h.ctx
	parent := h.createRoot(nil)
	childID := h.createChild(parent, subagent.Link{TaskCallID: "cand"})
	seedChildCandidateConfirm(t, h, childID)
	h.startInboxWake()
	finalizeTestChild(ctx, t, h.mgr, childID)
	link := h.link(childID)
	require.NotNil(t, link)
	assert.Equal(t, sessionwire.SubagentOutcomeCompleted, link.Outcome)
	assert.Contains(t, link.Result, "the full child answer", "the child result is the candidate answer")
	assert.NotContains(t, link.Result, "why I am stopping", "the ack never becomes the child result")
}

// Error status must override a stale confirmed-answer pointer.
func TestSubagentResult_ErrorBeatsStalePointer(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	ctx := h.ctx
	var err error
	parent := h.createRoot(nil)
	childID := h.createChild(parent, subagent.Link{TaskCallID: "stale"})
	seedChildCandidateConfirm(t, h, childID)

	// The child then errors (max iterations persists error status).
	require.NoError(t, h.store.UpdateSessionStatus(ctx, childID, sessionwire.SessionStatusError))
	_, err = h.store.Commit(ctx, sessionwire.Commit{SessionID: childID, Messages: []*transcript.Message{{
		Role: "assistant", ToolCalls: json.RawMessage(`[{"id":"x","name":"bash","arguments":{}}]`),
	}}})
	require.NoError(t, err)
	h.startInboxWake()
	finalizeTestChild(ctx, t, h.mgr, childID)
	link := h.link(childID)
	require.NotNil(t, link)
	assert.Equal(t, sessionwire.SubagentOutcomeIncomplete, link.Outcome,
		"the pointer must not mask a failed child: error precedence gives the incomplete outcome")
	assert.Contains(t, link.Result, "without a final answer", "the failure result stands")
	assert.NotContains(t, link.Result, "the full child answer")
}

// A last tool call without a final answer terminalizes as incomplete and reports that outcome to its parent.
func TestFinalizeChild_IncompleteWhenNoFinalAnswer(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	ctx := h.ctx
	parent := h.createRoot(nil)
	childID := h.createChild(parent, subagent.Link{TaskCallID: "bg"})

	// The child's last message is a tool call — it stopped mid-tool / hit its cap.
	toolCalls, err := json.Marshal([]llmwire.ToolCall{{ID: "x", Name: "bash", Arguments: []byte(`{}`)}})
	require.NoError(t, err)
	_, err = h.store.Commit(ctx, sessionwire.Commit{SessionID: childID, Messages: []*transcript.Message{{
		Role: llmwire.RoleAssistant, ToolCalls: toolCalls,
	}}})
	require.NoError(t, err)
	// Max-iterations persists status "error" with errored == false.
	require.NoError(t, func() error {
		iteration := 12
		status := sessionwire.SessionStatusError
		_, err := h.store.Commit(
			ctx, sessionwire.Commit{
				SessionID: childID,
				State:     sessionwire.StatePatch{Iteration: &iteration, Status: &status},
			},
		)
		return err
	}())
	h.startInboxWake()
	finalizeTestChild(ctx, t, h.mgr, childID)
	link := h.link(childID)
	assert.Equal(t, sessionwire.SubagentOutcomeIncomplete, link.Outcome, "no final answer → incomplete")
	assert.Contains(t, link.Result, "without a final answer")
	assert.Contains(t, link.Result, "12", "result note carries the iteration count")
	assert.Equal(t, sessionwire.SubagentStateError, link.State, "max-iterations keeps the state=error lifecycle value")

	// The parent receives the explicit incomplete outcome, never a masked completed.
	h.waitDelivered(childID)
	h.waitAnswer(parent, "")
	completionMessages := h.messages(parent)
	completionText := ""
	needle := "child_id: " + strconv.FormatInt(childID, 10)
	for _, message := range slices.Backward(completionMessages) {
		if message.Role == llmwire.RoleUser && strings.Contains(message.Content, "<subagent_completion>") &&
			strings.Contains(message.Content, needle) {
			completionText = message.Content
			break
		}
	}
	assert.Contains(t, completionText, "outcome: incomplete")
}

// Reactivation clears the confirmed pointer; a later background yield must return its own text, never the old answer.
func TestSubagentResult_BackgroundYieldFallsBackToYieldText(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	ctx := h.ctx
	parent := h.createRoot(nil)
	childID := h.createChild(parent, subagent.Link{TaskCallID: "yield"})

	// Activation 1: candidate + confirm leaves the durable pointer.
	seedChildCandidateConfirm(t, h, childID)

	// Promotion, rather than enqueue, clears the stale confirmed pointer and completion check together.
	input, err := h.store.Enqueue(
		ctx, sessionstore.Input{
			SessionID:  childID,
			Source:     sessionwire.InputSourceProcess,
			Content:    "wake",
			Attributes: nil,
		},
	)
	require.NoError(t, err)
	_, err = h.store.Commit(
		ctx, sessionwire.Commit{
			SessionID: input.Input.SessionID,
			Accept: []sessionwire.Accept{
				{
					InputID:    input.Input.ID,
					State:      sessionwire.InputStateAccepted,
					Content:    "wake",
					LinkRef:    -1,
					ModelBound: true,
				},
			},
		},
	)
	require.NoError(t, err)

	// Activation 2 ends in a plain yield final (no pending check).
	_, err = h.store.Commit(ctx, sessionwire.Commit{SessionID: childID, Messages: []*transcript.Message{{
		Role: "assistant", Content: "fresh yield text",
	}}})
	require.NoError(t, err)
	require.NoError(t, h.store.UpdateSessionStatus(ctx, childID, sessionwire.SessionStatusCompleted))
	var pointer int64
	require.NoError(t, h.db.QueryRowContext(ctx,
		`SELECT COALESCE(completion_check_confirmed_answer_id, 0) FROM sessions WHERE id = ?`,
		childID).Scan(&pointer))
	assert.Zero(t, pointer, "external input clears the stale pointer")
	h.startInboxWake()
	finalizeTestChild(ctx, t, h.mgr, childID)
	link := h.link(childID)
	require.NotNil(t, link)
	assert.Equal(t, sessionwire.SubagentOutcomeCompleted, link.Outcome)
	assert.Contains(t, link.Result, "fresh yield text", "the fallback is the real final text")
	assert.NotContains(t, link.Result, "the full child answer",
		"the stale confirmed answer must not resurface as the result")
}

type panickingChildCommitAgent struct {
	sessionbuild.Agent
	store *sessionstore.Store
	once  sync.Once
}

func (s *panickingChildCommitAgent) Commit(
	ctx context.Context,
	commit sessionwire.Commit,
) (*sessionwire.CommitResult, error) {
	if commit.ObserveBudget && commit.State.Iteration != nil && *commit.State.Iteration > 0 {
		record, err := s.store.GetSession(ctx, commit.SessionID)
		if err != nil {
			return nil, fmt.Errorf("load panic fixture session: %w", err)
		}
		if record.ParentID != 0 {
			s.once.Do(func() { panic("boom in child") })
		}
	}
	result, err := s.Agent.Commit(ctx, commit)
	if err != nil {
		return nil, fmt.Errorf("commit panic fixture session: %w", err)
	}
	return result, nil
}

type stoppingGateStore struct {
	Store
	sessionID   int64
	written     chan struct{}
	release     chan struct{}
	writtenOnce sync.Once
	releaseOnce sync.Once
}

func (s *stoppingGateStore) UpdateSessionStatus(
	ctx context.Context,
	id int64,
	status sessionwire.SessionStatus,
) error {
	if err := s.Store.UpdateSessionStatus(ctx, id, status); err != nil {
		return err
	}
	if id == s.sessionID && status == sessionwire.SessionStatusStopping {
		s.writtenOnce.Do(func() { close(s.written) })
		<-s.release
	}
	return nil
}

// drainNotifications collects everything buffered on a per-session subscription.
func drainNotifications(ch <-chan sessionevent.Notification) []sessionevent.Notification {
	var out []sessionevent.Notification
	for {
		select {
		case n := <-ch:
			out = append(out, n)
		case <-time.After(200 * time.Millisecond):
			return out
		}
	}
}

// The parent must finish only after its blocking child's result arrives.
func blockingParentRespond(childBody func() *llmwire.Response) func(string, []llmwire.Message) *llmwire.Response {
	return func(_ string, msgs []llmwire.Message) *llmwire.Response {
		if hasUserContaining(msgs, "CHILD_TASK") {
			return childBody()
		}
		if hasToolResultFor(msgs, "task") {
			return textReply("parent done")
		}
		return callReply(taskCallID, "task", `{"prompt":"CHILD_TASK","description":"c","subagent_type":"general"}`)
	}
}

// Each missing tool must yield an unknown-tool result before the probe finishes.
func probeMissingTools(msgs []llmwire.Message, prefix string, ids []string) *llmwire.Response {
	for i, id := range ids {
		if hasToolResultFor(msgs, id) {
			continue
		}
		return callReply(fmt.Sprintf("%s-probe-%d", prefix, i), id, `{}`)
	}
	return textReply(prefix + " done")
}

func assertNotOffered(t *testing.T, offered map[string]bool, ids []string) {
	t.Helper()
	for _, id := range ids {
		assert.NotContains(t, offered, id, "gated tool %q must not reach the model", id)
	}
}

// A subagent must never reach the control plane, whatever its allowlist says.
var controlPlaneTools = []string{tool.IDSleep, tool.IDTask, tool.IDSchedule}

var configPlaneTools = []string{tool.IDConfigEdit, tool.IDConfigRead}

const scoutAgentFile = `---
name: scout
description: Restricted project research subagent
tools:
  - read
  - grep
---
You are the project scout.
`

const wideAgentFile = `---
name: wide
description: Project subagent with an unrestricted tool list
tools:
  - "*"
---
You are the wide project agent.
`

const batcherAgentFile = `---
name: batcher
description: Project subagent granted parallel reads only
tools:
  - read
  - batch
---
You are the batcher.
`

// Pause long enough to settle spawning while keeping the recorded child trace bounded.
const childHoldRounds = 3

const childTotalRounds = 12

func runIncompleteChildResponse(
	t *testing.T,
	childResponse *llmwire.Response,
) (*harness, subagent.Link) {
	t.Helper()
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "CHILD_EMPTY_TOOL_FINISH") {
			return childResponse
		}
		if hasToolResultFor(messages, tool.IDTask) {
			return textReply("parent handled incomplete child")
		}
		return taskResponse("CHILD_EMPTY_TOOL_FINISH", "empty finish")
	}
	h := newHarness(t, harnessOptions{respond: respond})

	parentID := h.send("start empty-finish child", nil)
	link := h.waitLink(parentID, taskCallID)
	h.waitDelivered(link.ChildID)
	h.waitAnswer(parentID, "")
	current, err := h.links.GetLink(h.ctx, link.ChildID)
	require.NoError(t, err)
	return h, *current
}

func taskResponse(prompt, description string) *llmwire.Response {
	return callReply(taskCallID, tool.IDTask, `{"prompt":"`+prompt+`","description":"`+description+
		`","subagent_type":"general"}`)
}

// Stages a hidden candidate and host nudge followed by confirmation, returning the candidate's transcript ID.
func seedChildCandidateConfirm(t *testing.T, h *harness, childID int64) int64 {
	t.Helper()
	ctx := h.ctx
	stored := func(role, content string) *transcript.Message {
		return &transcript.Message{Role: role, Content: content}
	}
	iteration := 1
	_, err := h.store.Commit(
		ctx, sessionwire.Commit{
			SessionID: childID,
			Messages: []*transcript.Message{
				stored("assistant", "the full child answer"),
				stored("user", "[AUTOMATED CHECK] second look"),
			},
			State: sessionwire.StatePatch{Iteration: &iteration, Candidate: &sessionwire.CandidateChange{NextRef: 0}},
		},
	)
	require.NoError(t, err)
	state, err := h.store.LoadCompletionCheckState(ctx, childID)
	require.NoError(t, err)
	require.NotNil(t, state.CandidateID)
	candidateID := *state.CandidateID
	iteration = 2
	_, err = h.store.Commit(
		ctx, sessionwire.Commit{
			SessionID: childID,
			Messages:  []*transcript.Message{stored("assistant", "why I am stopping")},
			State: sessionwire.StatePatch{
				Iteration:         &iteration,
				ConfirmedAnswerID: &candidateID,
				Candidate:         &sessionwire.CandidateChange{Expected: candidateID, NextRef: -1},
			},
		},
	)
	require.NoError(t, err)
	require.NoError(t, h.store.UpdateSessionStatus(ctx, childID, sessionwire.SessionStatusCompleted))
	var pointer int64
	require.NoError(t, h.db.QueryRowContext(ctx,
		`SELECT COALESCE(completion_check_confirmed_answer_id, 0) FROM sessions WHERE id = ?`,
		childID).Scan(&pointer))
	require.Equal(t, candidateID, pointer, "confirm set the durable answer pointer")
	return candidateID
}

func (h *gatingHarness) assertUnknownTools(sessionID int64, ids []string) {
	h.t.Helper()
	msgs := h.messages(sessionID)
	require.NoError(h.t, llmtest.ValidateToolPairing(msgs), "child transcript must stay provider-valid")
	for _, id := range ids {
		assert.Equal(h.t, 1, countToolResultsFor(msgs, id), "one result for the %q probe", id)
		toolOutput := lastToolResultContent(msgs, id)
		assert.Contains(h.t, toolOutput, "unknown tool: "+id)
	}
}
