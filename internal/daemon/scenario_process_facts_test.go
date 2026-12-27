package daemon

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestHarnessScenario_TimedOutCompletionSaysWhyAndWhatWasCaptured(t *testing.T) {
	for _, tc := range []struct {
		name    string
		command string
		output  string
	}{
		{name: "long line", command: "head -c 19997 /dev/zero | tr '\\000' x; printf END; sleep 30", output: "END"},
		{name: "empty", command: "sleep 30", output: "nothing was captured: the command printed no text to stdout or stderr"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
				return textReply("timeout facts observed")
			}})
			installScenarioProcessService(t, h)
			collector := h.collect()
			root := h.createRoot(nil)
			service := h.agentSupervisor(root)
			require.NoError(t, h.store.UpdateSessionStatus(h.ctx, root, sessionwire.SessionStatusCompleted))
			handle, err := service.Session(h.agentClient(root), h.projectID, root).
				Start(h.ctx, processsupervisor.Spec{
					ToolCallID: "timeout-facts",
					Deadline:   3 * time.Second, Advertise: true,
				}, func(ctx context.Context) (*exec.Cmd, error) {
					return exec.CommandContext(ctx, "sh", "-c", tc.command), nil
				})
			require.NoError(t, err)
			process := handle.Record()
			collector.waitMessage(root, "timeout facts observed")
			collector.waitIdleAfter(root, "timeout facts observed")
			assert.Equal(
				t,
				sessionwire.ProcessStateTimedOut,
				h.waitProcess(process.ID, sessionwire.ProcessStateTimedOut).State,
			)
			messages := h.messages(root)
			require.Equal(t, 1, countUserCompletions(messages, "<process_completion>"))
			var completion string
			for _, message := range messages {
				if message.Role == llmwire.RoleUser && strings.Contains(message.Content, "<process_completion>") {
					completion = message.Content
				}
			}
			assert.Contains(
				t,
				completion,
				"state: timed_out\nreason: killed at its 3s deadline, the timeout of its bash call\nexit_code: unavailable",
			)
			assert.Contains(t, completion, tc.output+"\n</process_completion>")
			assert.Equal(t, 1, h.processInputs(process.ID))
		})
	}
}

func TestHarnessScenario_CancelledProcessVersusStoppedProcess(t *testing.T) {
	ready := make(chan struct{})
	defer closeOnce(ready)
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "inspect the stopped process") {
			if toolResultForCallID(messages, "inspect-stopped") != nil {
				return textReply("stopped process inspected")
			}
			id := backgroundProcessID(messages)
			return callReply("inspect-stopped", tool.IDCancelProcess, `{"process_id":"`+id+`"}`)
		}
		if hasToolResultFor(messages, tool.IDCancelProcess) {
			return textReply("first process cancelled")
		}
		if toolResultForCallID(messages, "start-second") != nil {
			<-ready
			first := toolResultForCallID(messages, "start-first")
			id := backgroundProcessID([]llmwire.Message{*first})
			return callReply("cancel-first", tool.IDCancelProcess, `{"process_id":"`+id+`"}`)
		}
		if hasToolResultFor(messages, "bash") {
			return callReply("start-second", "bash", `{"command":"sleep 30","background":true}`)
		}
		return callReply(
			"start-first",
			"bash",
			`{"command":"printf captured-before-cancel; sleep 30","background":true}`,
		)
	}
	h := newHarness(t, harnessOptions{respond: respond})
	installScenarioProcessService(t, h)
	collector := h.collect()
	root := h.send("start two processes and cancel the first", nil)
	var first, second sessionwire.Process
	h.waitUntil("both processes started and first output captured", func() bool {
		messages := h.messages(root)
		firstResult := toolResultForCallID(messages, "start-first")
		secondResult := toolResultForCallID(messages, "start-second")
		if firstResult == nil || secondResult == nil {
			return false
		}
		var err error
		first, err = h.mgr.processStore.GetProcess(h.ctx, backgroundProcessID([]llmwire.Message{*firstResult}))
		if err != nil {
			return false
		}
		second, err = h.mgr.processStore.GetProcess(h.ctx, backgroundProcessID([]llmwire.Message{*secondResult}))
		if err != nil {
			return false
		}
		output, err := os.ReadFile(first.OutputPath)
		return err == nil && string(output) == "captured-before-cancel"
	})
	close(ready)
	collector.waitMessage(root, "first process cancelled")
	collector.waitIdleAfter(root, "first process cancelled")
	assert.Contains(t, toolResultForCallID(h.messages(root), "cancel-first").Content,
		"Last output (all of it is in "+first.OutputPath+"):\ncaptured-before-cancel")
	assert.Equal(
		t,
		sessionwire.ProcessIntentAgentCancelled,
		h.waitProcess(first.ID, sessionwire.ProcessStateCancelled).HostIntent,
	)
	h.say(root, "/stop")
	h.waitUntil("session stopped", func() bool { return h.session(root).Status == sessionwire.SessionStatusStopped })
	assert.Equal(
		t,
		sessionwire.ProcessIntentSessionStopped,
		h.waitProcess(second.ID, sessionwire.ProcessStateCancelled).HostIntent,
	)
	h.say(root, "inspect the stopped process")
	collector.waitMessage(root, "stopped process inspected")
	collector.waitIdleAfter(root, "stopped process inspected")
	assert.Contains(
		t,
		toolResultForCallID(h.messages(root), "inspect-stopped").Content,
		"Process "+second.ID+" is already cancelled; no cancellation was needed. Reason: cancelled because its session was stopped.",
	)
	assert.Zero(t, countUserCompletions(h.messages(root), "<process_completion>"))
	assert.Zero(t, h.processInputs(first.ID))
	assert.Zero(t, h.processInputs(second.ID))
}

func TestHarnessScenario_SecondBackgroundStartListsTheFirst(t *testing.T) {
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if toolResultForCallID(messages, "second-start") != nil {
			return textReply("both background starts observed")
		}
		if hasToolResultFor(messages, "bash") {
			return callReply("second-start", "bash", `{"command":"sleep 29","background":true}`)
		}
		return callReply("first-start", "bash", `{"command":"sleep 30","background":true}`)
	}
	h := newHarness(t, harnessOptions{respond: respond})
	installScenarioProcessService(t, h)
	collector := h.collect()
	root := h.send("start two background processes", nil)
	collector.waitMessage(root, "both background starts observed")
	collector.waitIdleAfter(root, "both background starts observed")
	messages := h.messages(root)
	first := toolResultForCallID(messages, "first-start")
	second := toolResultForCallID(messages, "second-start")
	require.NotNil(t, first)
	require.NotNil(t, second)
	firstID := backgroundProcessID([]llmwire.Message{*first})
	secondID := backgroundProcessID([]llmwire.Message{*second})
	assert.NotContains(t, first.Content, "Other background processes")
	_, list, found := strings.Cut(
		second.Content,
		"Other background processes of this agent are still running; if this command repeats one of them, cancel one:\n",
	)
	assert.True(t, found)
	assert.Contains(t, list, "- process "+firstID+" (started ")
	assert.Contains(t, list, "): sleep 30; output file ")
	assert.NotContains(t, list, secondID)
	assert.Equal(t, sessionwire.ProcessStateRunning, h.waitProcess(firstID, sessionwire.ProcessStateRunning).State)
}

func TestHarnessScenario_RestartListsNoDeadProcess(t *testing.T) {
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "<process_completion>") {
			if hasToolResultFor(messages, tool.IDCancelProcess) {
				return textReply("restart process facts observed")
			}
			return callReply("cancel-missing-after-restart", tool.IDCancelProcess, `{"process_id":"bgp_wrong"}`)
		}
		if hasToolResultFor(messages, "bash") {
			return textReply("process running before shutdown")
		}
		return callReply("before-shutdown", "bash", `{"command":"sleep 30","background":true}`)
	}
	dbPath := filepath.Join(t.TempDir(), "process-facts-restart.db")
	first := newHarness(t, harnessOptions{dbPath: dbPath, respond: respond})
	installScenarioProcessService(t, first)
	root := first.send("start a process before shutdown", nil)
	first.waitAnswer(root, "process running before shutdown")
	id := backgroundProcessID(first.messages(root))
	require.NotEmpty(t, id)
	first.shutdown()
	second := newHarness(t, harnessOptions{dbPath: dbPath, respond: respond})
	installScenarioProcessService(t, second)
	collector := second.collect()
	require.NoError(t, second.mgr.Start(second.ctx))
	collector.waitMessage(root, "restart process facts observed")
	collector.waitIdleAfter(root, "restart process facts observed")
	messages := second.messages(root)
	assert.True(
		t,
		hasUserContaining(
			messages,
			"state: interrupted\nreason: the coagent daemon or the agent process of this session stopped while it was running",
		),
	)
	assert.Contains(t, lastToolResultContent(messages, tool.IDCancelProcess),
		"background process not found for this agent; this agent has no running background processes")
	assert.Equal(
		t,
		sessionwire.ProcessStateInterrupted,
		second.waitProcess(id, sessionwire.ProcessStateInterrupted).State,
	)
	assert.Equal(t, 1, countUserCompletions(messages, "<process_completion>"))
	assert.Equal(t, 1, second.processInputs(id))
}
