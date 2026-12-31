package daemon

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

type heldProcessCleanup struct {
	backgroundprocess.Service
	entered chan struct{}
	release chan struct{}
}

type heldParkedCancelAgent struct {
	agent.Server
	entered chan struct{}
	release chan struct{}
}

func TestHarnessScenario_AStopOfAParkedBlockJoinsItsProcess(t *testing.T) {
	for _, command := range []string{"/stop", "StopRun"} {
		t.Run(command, func(t *testing.T) {
			h, id, session, process := parkedBlockWithProcess(t)
			previous := h.treeAgent(session)
			require.NotNil(t, previous)
			cleanup := &heldProcessCleanup{
				Service: h.mgr.processes, entered: make(chan struct{}), release: make(chan struct{}),
			}
			h.mgr.processes = cleanup
			t.Cleanup(func() { closeOnce(cleanup.release) })
			stopped := make(chan error, 1)
			go func() {
				if command == "StopRun" {
					stopped <- h.mgr.StopRun(h.ctx, id, "")
				} else {
					stopped <- h.mgr.sendToSession(h.ctx, session, "/stop")
				}
			}()
			select {
			case <-cleanup.entered:
				assert.Zero(t, h.execution(id, "Z").SessionID, "Z waits for the preserved process")
				h.waitProcess(process.ID, sessionwire.ProcessStateRunning)
				closeOnce(cleanup.release)
				require.NoError(t, receiveRetirementValue(t, stopped))
			case err := <-stopped:
				require.NoError(t, err)
				t.Error("stop returned without joining the parked block's process")
			case <-time.After(5 * time.Second):
				t.Fatal("stop neither joined its process nor returned")
			}
			assertParkedBlockStopped(t, h, id, session, process, command)
			select {
			case <-previous.gone:
			default:
				t.Error("stop returned before the tree's agent ended")
			}
		})
	}
}

func TestHarnessScenario_AParkedBlocksFailedCleanupCanBeStoppedAgain(t *testing.T) {
	h, id, session, process := parkedBlockWithProcess(t)
	cleanup := h.mgr.processes
	failure := errors.New("record intent unavailable")
	h.mgr.processes = backgroundprocess.NewService(&refusingCancelLedger{
		Store: h.mgr.processStore, processID: process.ID, err: failure,
	})
	err := h.mgr.sendToSession(h.ctx, session, "/stop")
	require.ErrorIs(t, err, failure)
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(session).Status)
	assert.Equal(t, controllerapi.BlockRunning, h.execution(id, "L").State)
	assert.Zero(t, h.execution(id, "Z").SessionID)
	h.mgr.processes = cleanup
	require.NoError(t, h.mgr.sendToSession(h.ctx, session, "/stop"))
	assertParkedBlockStopped(t, h, id, session, process, "/stop")
}

func TestHarnessScenario_AParkedBlocksCleanupRefusesNewWork(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	h, id, session, process := parkedBlockWithProcess(t, func(server agent.Server) agent.Server {
		return &heldParkedCancelAgent{Server: server, entered: entered, release: release}
	})
	t.Cleanup(func() { closeOnce(release) })
	stopped := make(chan error, 1)
	go func() { stopped <- h.mgr.sendToSession(h.ctx, session, "/stop") }()
	waitForScenarioSignal(t, entered, "process join outside the tree fence")
	err := h.mgr.sendToSession(h.ctx, session, "a turn during cleanup")
	require.ErrorIs(t, err, sessionstore.ErrSessionNotAcceptingInput)
	assert.False(t, h.mgr.HasActiveLoop(session), "cleanup must not admit another runner")
	assert.Zero(t, h.execution(id, "Z").SessionID)
	closeOnce(release)
	require.NoError(t, receiveRetirementValue(t, stopped))
	assertParkedBlockStopped(t, h, id, session, process, "/stop")
}

func TestHarnessScenario_AnOrdinaryParkedStopKeepsItsProcessAndAnswer(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	session := h.ask("my work", "done")
	process := parkWithProcess(t, h, session)
	assertParkedStopKeepsWork(t, h, session, process, "done")
}

func TestHarnessScenario_ALaterParkedTurnOfAnEndedBlockKeepsItsProcess(t *testing.T) {
	for _, end := range []string{"answer", "/stop", "StopRun"} {
		t.Run(end, func(t *testing.T) {
			h, id, session := endedBlockForLaterWork(t, end)
			state := h.execution(id, "Ask").State
			h.reply(session, "my later work", "ready")
			process := parkWithProcess(t, h, session)
			assertParkedStopKeepsWork(t, h, session, process, "ready")
			assert.Equal(t, state, h.execution(id, "Ask").State)
			if end == "StopRun" {
				require.NoError(t, h.mgr.StopRun(h.ctx, id, ""))
				h.waitProcess(process.ID, sessionwire.ProcessStateRunning)
			}
		})
	}
}

func (s *heldProcessCleanup) RecordCancel(
	ctx context.Context,
	sessions []int64,
	intent sessionwire.ProcessIntent,
) (int, error) {
	closeOnce(s.entered)
	<-s.release
	return s.Service.RecordCancel(ctx, sessions, intent)
}

func (a *heldParkedCancelAgent) Follow(ctx context.Context, consume func(*agentv1.AttachResponse)) error {
	return a.Server.Follow(ctx, func(message *agentv1.AttachResponse) {
		if message.GetCancelProcesses() != nil {
			closeOnce(a.entered)
			<-a.release
		}
		consume(message)
	})
}

func parkedBlockWithProcess(
	t *testing.T, decorate ...func(agent.Server) agent.Server,
) (*harness, int64, int64, sessionwire.Process) {
	t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { closeOnce(release) })
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "HOLD_TARGET") {
			closeOnce(entered)
			<-release
		}
		return textReply("ready")
	}})
	if len(decorate) != 0 {
		h.decorateAgent = decorate[0]
	}

	id := h.startRun(stopJoinDefinition(false), nil)
	waitForScenarioSignal(t, entered, "block runner")
	session := h.execution(id, "L").SessionID
	process := preservedProcess(t, h, session)
	park(t, h, session, release)
	h.waitProcess(process.ID, sessionwire.ProcessStateRunning)
	return h, id, session, process
}

func parkWithProcess(t *testing.T, h *harness, session int64) sessionwire.Process {
	t.Helper()
	process := preservedProcess(t, h, session)
	fireHandoffBudget(t, h, session)
	h.mgr.startPark(session)
	h.waitUntil("tree parked with its process", func() bool {
		return h.session(session).Status == sessionwire.SessionStatusStopped && !h.mgr.parks.active(session)
	})
	h.waitProcess(process.ID, sessionwire.ProcessStateRunning)
	return process
}

func preservedProcess(t *testing.T, h *harness, session int64) sessionwire.Process {
	t.Helper()
	process := startScenarioProcess(t, h, session, session, "sleep 30")
	supervisor := h.agentSupervisor(session)
	t.Cleanup(func() {
		require.NoError(
			t,
			supervisor.CancelSessions(context.Background(), []int64{session}, sessionwire.ProcessIntentSessionStopped),
		)
	})
	return process
}

func assertParkedBlockStopped(
	t *testing.T, h *harness, id, session int64, process sessionwire.Process, command string,
) {
	t.Helper()
	current, err := h.mgr.processStore.GetProcess(h.ctx, process.ID)
	require.NoError(t, err)
	assert.NotEqual(t, sessionwire.ProcessStateRunning, current.State, "the process must end before stop returns")
	assert.Equal(t, controllerapi.BlockStopped, h.execution(id, "L").State)
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(session).Status)
	if command == "/stop" {
		h.waitBlock(id, "Z", controllerapi.BlockDone)
	} else {
		assert.Zero(t, h.execution(id, "Z").SessionID)
	}
}

func assertParkedStopKeepsWork(t *testing.T, h *harness, session int64, process sessionwire.Process, answer string) {
	t.Helper()
	for range 2 {
		h.say(session, "/stop")
		h.waitProcess(process.ID, sessionwire.ProcessStateRunning)
		latest, err := h.store.LatestMessage(h.ctx, session)
		require.NoError(t, err)
		assert.Equal(t, "Session already stopped.", latest)
		stored, found, err := h.store.Answer(h.ctx, session)
		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, answer, stored)
	}
}

func endedBlockForLaterWork(t *testing.T, end string) (*harness, int64, int64) {
	t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { closeOnce(release) })
	h := newHarness(t, harnessOptions{respond: func(_ string, _ []llmwire.Message) *llmwire.Response {
		closeOnce(entered)
		<-release
		return textReply("ready")
	}})
	id := h.startRun(onlyAsk("ask"), nil)
	waitForScenarioSignal(t, entered, "block runner")
	session := h.execution(id, "Ask").SessionID
	switch end {
	case "answer":
		closeOnce(release)
		h.waitRun(id, controllerapi.RunSucceeded)
	case "/stop":
		h.say(session, "/stop")
	case "StopRun":
		require.NoError(t, h.mgr.StopRun(h.ctx, id, ""))
	}
	closeOnce(release)
	return h, id, session
}
