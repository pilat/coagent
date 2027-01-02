package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

type stoppedBoxes struct {
	environment.Service
	refs []environment.BoxRef
	seen func()
	err  error
}

func (e *stoppedBoxes) StopBox(_ context.Context, ref environment.BoxRef) error {
	e.refs = append(e.refs, ref)
	if e.seen != nil {
		e.seen()
	}
	return e.err
}

func stopBoxes(h *harness) *stoppedBoxes {
	boxes := &stoppedBoxes{Service: h.mgr.environments}
	h.setEnvironments(boxes)
	return boxes
}

func TestScenario_StopBoxStopsTheRunThatWorksInIt(t *testing.T) {
	respond, entered := blockedRespond(t)
	h := newHarness(t, harnessOptions{respond: respond})
	id := h.startRun(onlyAsk("ask"), nil)
	waitForScenarioSignal(t, entered, "the working block")
	session := h.execution(id, "Ask").SessionID
	entry := h.treeAgent(session)
	require.NotNil(t, entry)
	boxes := stopBoxes(h)
	boxes.seen = func() {
		select {
		case <-entry.gone:
		default:
			t.Error("the container was stopped before its agent had left")
		}
	}

	require.NoError(t, h.mgr.StopBox(h.ctx, h.projectID, ""))
	assert.Equal(t, []environment.BoxRef{{ProjectID: h.projectID, WorkDir: h.workDir()}}, boxes.refs)
	assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
	assert.Equal(t, controllerapi.BlockStopped, h.execution(id, "Ask").State)
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(session).Status)
	assert.Nil(t, h.treeAgent(session))
	assert.Empty(t, lossErrorRows(h, session))

	next := h.restart(func(string, []llmwire.Message) *llmwire.Response {
		t.Error("a stopped box has no work left to resume")
		return textReply("again")
	})
	next.startInboxWake()
	require.NoError(t, next.mgr.Start(next.ctx))
	assert.Equal(t, controllerapi.RunStopped, next.runDetails(id).Run.State)
	assert.Nil(t, next.treeAgent(session))
}

func TestScenario_StopBoxEndsACommandBlockAndSparesTheOtherBox(t *testing.T) {
	probe := newCommandJoinProbe(t)
	h := newHarness(t, harnessOptions{respond: trivialRespond, runCommand: probe.run})
	t.Cleanup(func() { closeOnce(probe.release) })
	other := h.ask("stay in the default box", "done")
	waitBoxTreeIdle(h, other)
	neighbour := h.treeAgent(other)
	require.NotNil(t, neighbour)
	definition := commandOnlyDefinition()
	definition.Image = "node:22-bookworm"
	id := h.startRun(definition, nil)
	waitForScenarioSignal(t, probe.started, "the command")
	boxes := stopBoxes(h)
	boxes.seen = func() {
		select {
		case <-probe.gone:
		default:
			t.Error("the container was stopped before its command had left")
		}
	}

	stopped := make(chan error, 1)
	go func() { stopped <- h.mgr.StopBox(h.ctx, h.projectID, definition.Image) }()
	waitForScenarioSignal(t, probe.ending, "the command is ending")
	select {
	case err := <-stopped:
		t.Fatalf("StopBox returned while the command was still leaving: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	closeOnce(probe.release)
	require.NoError(t, receiveRetirementValue(t, stopped))
	assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
	require.Len(t, boxes.refs, 1)
	assert.Equal(t, definition.Image, boxes.refs[0].Image)
	assert.Same(t, neighbour, h.treeAgent(other), "another box of the project keeps its agent")
}

func TestScenario_StopBoxEndsSessionsAndSendsIdleAgentsAway(t *testing.T) {
	for _, activity := range []string{"working run", "background process", "open read", "idle"} {
		t.Run(activity, func(t *testing.T) {
			working, release := make(chan struct{}), make(chan struct{})
			h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
				if hasUserContaining(messages, "KEEP_WORKING") {
					closeOnce(working)
					<-release
				}
				return textReply("done")
			}})
			t.Cleanup(func() { closeOnce(release) })
			root := h.ask("warm the box", "done")
			waitBoxTreeIdle(h, root)
			entry := h.treeAgent(root)
			require.NotNil(t, entry)
			if activity != "idle" {
				keepBoxAtWork(h, root, entry, activity, working)
			}
			boxes := stopBoxes(h)

			require.NoError(t, h.mgr.StopBox(h.ctx, h.projectID, ""))
			assert.Len(t, boxes.refs, 1)
			waitForScenarioSignal(t, entry.gone, "the agent has left")
			assert.Nil(t, h.treeAgent(root))
			assert.Empty(t, lossErrorRows(h, root))
			want := sessionwire.SessionStatusCompleted
			if activity == "working run" || activity == "background process" {
				want = sessionwire.SessionStatusStopped
			}
			assert.Equal(t, want, h.session(root).Status)
			processes, err := h.mgr.processStore.ListRunningByRoot(h.ctx, root)
			require.NoError(t, err)
			assert.Empty(t, processes)

			closeOnce(release)
			h.reply(root, "use the box again", "done")
			assert.NotNil(t, h.treeAgent(root), "the next message starts it again")
		})
	}
}

func TestScenario_StopBoxStopsTheChatThatHearsOfItsRun(t *testing.T) {
	respond, entered := blockedRespond(t)
	h := newHarness(t, harnessOptions{respond: respond})
	h.savePipeline(onlyAsk("ask"))
	chat := h.openProjectChat()
	id := h.chatRun(chat, "Test", nil)
	waitForScenarioSignal(t, entered, "the working block")
	stopBoxes(h)

	require.NoError(t, h.mgr.StopBox(h.ctx, h.projectID, ""))
	assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
	assert.Equal(t, 1, h.signals(chat))
	assert.Nil(t, h.treeAgent(chat), "the chat's answer does not start the box again")
	assert.False(t, h.mgr.HasActiveLoop(chat))
}

func TestScenario_StopBoxReportsWorkThatEnteredMeanwhile(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	boxes := stopBoxes(h)
	boxes.err = environment.ErrBoxInUse

	require.ErrorIs(t, h.mgr.StopBox(h.ctx, h.projectID, ""), errBoxEntered)
}
