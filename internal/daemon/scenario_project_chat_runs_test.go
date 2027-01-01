package daemon

import (
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestHarnessScenario_ABusyChatHearsOfARunsEndOnce(t *testing.T) {
	thinking, release := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { closeOnce(release) })
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "[Signal from coagent: run #") {
			return textReply("I see that it ended")
		}
		if hasUserContaining(messages, "think hard") {
			closeOnce(thinking)
			<-release
			return textReply("thought")
		}
		return textReply("block done")
	}})
	h.savePipeline(onlyAsk("ask"))
	chat := h.openProjectChat()
	h.say(chat, "think hard")
	waitForScenarioSignal(t, thinking, "the chat's turn")
	id := h.chatRun(chat, "Test", nil)
	h.waitRun(id, controllerapi.RunSucceeded)
	assert.Equal(t, 1, h.signals(chat), "the line lies in the inbox")
	assert.False(t, hasUserContaining(h.messages(chat), "[Signal from coagent"))

	closeOnce(release)
	h.waitAnswer(chat, "I see that it ended")
	h.requireInboxDrained(chat)
	assert.Equal(t, 1, h.signals(chat))
	rows, err := h.store.ChatOutputs(h.ctx, chat, 0, 100)
	require.NoError(t, err)
	found := false
	for _, row := range rows {
		if row.SignalRunID == id {
			assert.Zero(t, row.SignalTargetID)
			found = true
		}
	}
	assert.True(t, found, "the notice links to the run, independently of session watches")
}

func TestHarnessScenario_ARunsEndReachesTheChatAcrossARestart(t *testing.T) {
	command := newHeldCommand()
	first := newHarness(t, harnessOptions{respond: trivialRespond, runCommand: command.run})
	first.savePipeline(pipelineOf([]controllerapi.Block{bashBlock("Build", "build")}, after("", "Build")))
	chat := first.openProjectChat()
	id := first.chatRun(chat, "Test", nil)
	waitForScenarioSignal(t, command.started, "the command")

	second := first.restart(func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "[Signal from coagent: run #") {
			return textReply("I see that it ended")
		}
		return textReply("block done")
	})
	second.startInboxWake()
	require.NoError(t, second.mgr.Start(second.ctx))
	second.waitRun(id, controllerapi.RunFailed)
	second.waitAnswer(chat, "I see that it ended")
	assert.Equal(t, 1, second.signals(chat))

	third := second.restart(func(string, []llmwire.Message) *llmwire.Response {
		t.Error("nothing is left to do")
		return textReply("again")
	})
	third.startInboxWake()
	require.NoError(t, third.mgr.Start(third.ctx))
	assert.Equal(t, 1, third.signals(chat))
}

func TestHarnessScenario_TheChatsStopRunNamesWhoAskedAfterRestart(t *testing.T) {
	respond, entered := blockedRespond(t)
	first := newHarness(t, harnessOptions{respond: respond})
	interrupted := &interruptedCommandStore{Store: first.mgr.store}
	first.mgr.store = interrupted
	first.savePipeline(onlyAsk("ask"))
	chat := first.openProjectChat()
	id := first.chatRun(chat, "Test", nil)
	waitForScenarioSignal(t, entered, "the working block")
	session := first.execution(id, "Ask").SessionID

	_, err := first.projectChat().StopRun(first.ctx, chat, id)
	require.ErrorIs(t, err, errCommandInterrupted)
	require.Equal(t, sessionwire.InputStatePending, stopRecoveryInputState(first, interrupted.inputID))
	require.Zero(t, countStopOutput(first, session, interrupted.inputID, "started"))

	second := first.restart(trivialRespond)
	require.NoError(t, second.mgr.Start(second.ctx))
	second.waitUntil("recovered block stop complete", func() bool {
		return second.session(session).Status == sessionwire.SessionStatusStopped &&
			countStopOutput(second, session, interrupted.inputID, "completed") == 1
	})
	assert.Equal(t, sessionwire.InputStateHandled, stopRecoveryInputState(second, interrupted.inputID))
	assert.Equal(t, 1, countStopOutput(second, session, interrupted.inputID, "started"))
	want := fmt.Sprintf("⏳ Stopping… — asked by #%d the project's chat", chat)
	assert.Equal(t, 1, second.countOutbox(session, func(content string) bool { return content == want }))
}

func TestHarnessScenario_TheChatSteersARun(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { closeOnce(release) })
	var once sync.Once
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "\n\nHOLD") && !hasUserContaining(messages, "use tabs") {
			once.Do(func() { close(entered) })
			<-release
		}
		return textReply("done")
	}})
	h.savePipeline(pipelineOf(
		[]controllerapi.Block{aiBlock("Ask", "ask"), aiBlock("Work", "HOLD")}, after("", "Ask"), after("Ask", "Work"),
	))
	chat, host := h.openProjectChat(), h.projectChat()
	id := h.chatRun(chat, "Test", nil)
	waitForScenarioSignal(t, entered, "the working block")
	ended, working := h.execution(id, "Ask").SessionID, h.execution(id, "Work").SessionID

	_, err := host.SendToBlock(h.ctx, chat, ended, "use tabs")
	require.EqualError(t, err,
		fmt.Sprintf(`block "Ask" of run #%d has ended; a message would no longer change the run`, id))
	_, err = host.SendToBlock(h.ctx, chat, chat, "use tabs")
	require.EqualError(t, err, "cannot send to this session itself")
	text, err := host.SendToBlock(h.ctx, chat, working, "/stop use tabs")
	require.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("Message queued for session #%d.", working), text)
	text, err = host.ReadRun(h.ctx, chat, id, "Ask")
	require.NoError(t, err)
	assert.Contains(t, text, "- Ask: done, session #")
	assert.Contains(t, text, "Output of Ask, attempt 1:\n> done")

	own := h.createRoot(nil)
	_, err = host.SendToBlock(h.ctx, chat, own, "hello from here")
	require.NoError(t, err)
	h.waitAnswer(own, "done")
	assert.True(t, hasUserContaining(h.messages(own),
		fmt.Sprintf("[Message from coagent session #%d %q", chat, projectChatName)))
	assert.Equal(t, 1, h.countOutbox(own, func(content string) bool {
		return content == fmt.Sprintf("↪ from #%d %s\n\nhello from here", chat, projectChatName)
	}))

	text, err = host.StopRun(h.ctx, chat, id)
	require.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("Stopped run #%d.", id), text)
	h.waitWalk("the block's session is stopped", func() bool {
		return h.session(working).Status == sessionwire.SessionStatusStopped
	})
	assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
	h.waitAnswer(chat, "done")
	assert.Equal(t, 1, h.signals(chat))

	other := onlyAsk("HOLD")
	other.Name = "Other"
	theirs := h.startRun(other, nil)
	_, err = host.StopRun(h.ctx, chat, theirs)
	require.NoError(t, err, "the chat stops any run of its project")
	assert.Equal(t, 1, h.signals(chat), "and hears only of runs it started")
}

func TestHarnessScenario_AClearKeepsTheProjectsChatAndAKillEndsIt(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	h.savePipeline(onlyAsk("ask"))
	chat := h.openProjectChat()
	assert.Equal(t, chat, h.openProjectChat())
	h.reply(chat, "hello", "done")

	h.say(chat, "/clear")
	cleared := h.openProjectChat()
	assert.NotEqual(t, chat, cleared)
	_, err := h.projectChat().ListPipelines(h.ctx, chat)
	require.Error(t, err, "the old root is no chat any more")
	id := h.chatRun(cleared, "Test", nil)
	h.waitRun(id, controllerapi.RunSucceeded)
	h.waitAnswer(cleared, "done")
	assert.Equal(t, 1, h.signals(cleared))

	h.say(cleared, "/kill")
	h.waitUntil("killed", func() bool { return h.session(cleared).KilledAt != nil })
	next := h.openProjectChat()
	assert.NotEqual(t, cleared, next)
	assert.Equal(t, "fake-model", h.session(next).Model)
}

func TestHarnessScenario_AnEmptyProjectChatSurvivesRestart(t *testing.T) {
	folder := t.TempDir()
	first := newHarness(t, harnessOptions{
		respond:   trivialRespond,
		configure: func(cfg *config.Config) { cfg.WorkDir = folder },
	})
	id := first.openProjectChat()
	assert.Empty(t, first.messages(id))
	assert.Nil(t, first.treeAgent(id))

	second := first.restart(trivialRespond)
	require.NoError(t, second.mgr.Start(second.ctx))
	assert.Equal(t, id, second.openProjectChat())
	assert.Nil(t, second.treeAgent(id))
	second.reply(id, "first message", "done")

	require.NoError(t, os.Rename(folder, folder+"-moved"))
	_, err := second.mgr.OpenProjectChat(second.ctx, second.projectID)
	require.ErrorContains(t, err, "check the project's folder")
}
