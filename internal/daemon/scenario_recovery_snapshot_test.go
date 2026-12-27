package daemon

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

type heldRecoverySnapshot struct {
	backgroundprocess.Store
	held    atomic.Bool
	entered chan struct{}
	release chan struct{}
	rows    chan []sessionwire.Process
}

type countedRecoverySettlement struct {
	backgroundprocess.Service
	calls atomic.Int64
}

func TestScenario_ASecondAskingSessionNeverRecoversANewLiveProcess(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "live-process-release")
	require.NoError(t, syscall.Mkfifo(fifo, 0o600))
	release, err := os.OpenFile(fifo, os.O_RDWR, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = release.Close() })
	command := "read -r released < '" + fifo + "'"
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if !hasUserContaining(messages, "start a new live process") {
			return textReply("asking child finished")
		}
		if !hasToolResultFor(messages, "bash") {
			return callReply("live-after-recovery", "bash", `{"command":`+mustQuoteJSON(command)+`,"background":true}`)
		}
		return textReply("new live process started")
	}})
	root := h.createRoot(nil)
	previous := plantRecoveryProcess(t, h, root, "previous daemon output", false)
	child := prepareTreeResumeWork(t, h, root, "running child", "asking child")
	store := &heldRecoverySnapshot{
		Store:   h.mgr.processStore,
		entered: make(chan struct{}),
		release: make(chan struct{}),
		rows:    make(chan []sessionwire.Process, 1),
	}
	unblock := sync.OnceFunc(func() { close(store.release) })
	t.Cleanup(unblock)
	h.mgr.processStore = store
	h.mgr.unrecovered.Store(root, true)
	require.NoError(t, h.mgr.start(h.ctx, child))
	waitForScenarioSignal(t, store.entered, "second asking session reaches its row snapshot")
	value, present := h.mgr.trees.locks.Load(root)
	require.True(t, present)
	fence, valid := value.(*sessionTreeLock)
	require.True(t, valid)
	fenced := len(fence.token) == 0
	sent := make(chan error, 1)
	go func() { sent <- h.mgr.sendToSession(h.ctx, root, "start a new live process") }()
	if fenced {
		unblock()
	}
	h.waitAnswer(root, "new live process started")
	require.NoError(t, receiveRetirementValue(t, sent))
	live, err := store.Store.ListRunningByRoot(h.ctx, root)
	require.NoError(t, err)
	require.Len(t, live, 1)
	require.Equal(t, "live-after-recovery", live[0].ToolCallID)
	unblock()
	rows := receiveRetirementValue(t, store.rows)
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	require.NotContains(t, ids, live[0].ID, "a delayed recovery must never name the new process")
	assert.Contains(t, ids, previous.ID)
	h.waitUntil("both asking sessions leave recovery", func() bool {
		return !h.mgr.recoveries.active(root) && !h.mgr.recoveries.active(child)
	})
	current, err := store.GetProcess(h.ctx, live[0].ID)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.ProcessStateRunning, current.State)
	assert.Zero(t, h.processInputs(live[0].ID))
	h.say(root, "/stop")
}

func TestRecoverProcessRows_AnAlreadySettledTreeIsUntouched(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	process := plantRecoveryProcess(t, h, root, "settled output", false)
	h.agentClient(root)
	h.mgr.unrecovered.Store(root, true)
	require.NoError(t, h.mgr.recoverProcessRows(h.ctx, root, []sessionwire.Process{process}))
	settlement := &countedRecoverySettlement{Service: h.mgr.processes}
	h.mgr.processes = settlement

	err := h.mgr.recoverProcessRows(h.ctx, root, []sessionwire.Process{process})
	require.ErrorIs(t, err, errTreeSettled)
	assert.Zero(t, settlement.calls.Load())
	assert.Equal(t, 1, h.processInputs(process.ID))
}

func (s *heldRecoverySnapshot) ListRunningByRoot(ctx context.Context, rootID int64) ([]sessionwire.Process, error) {
	if !s.held.CompareAndSwap(false, true) {
		return s.Store.ListRunningByRoot(ctx, rootID)
	}
	close(s.entered)
	<-s.release
	rows, err := s.Store.ListRunningByRoot(ctx, rootID)
	s.rows <- rows
	return rows, err
}

func (s *countedRecoverySettlement) InterruptNonterminal(ctx context.Context, processes []sessionwire.Process,
	previews map[string]sessionwire.OutputPreview,
) (int, error) {
	s.calls.Add(1)
	return s.Service.InterruptNonterminal(ctx, processes, previews)
}
