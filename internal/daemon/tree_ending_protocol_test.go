package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestTreeEnding_HoldsTheFenceExceptWhileItWaits(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	first := h.treeEnding(root)
	requireEndingHeld(t, h.mgr, root)
	fenceCtx, cancelFence := context.WithCancel(h.ctx)
	cancelFence()
	_, err := h.mgr.lockSessionTree(fenceCtx, root)
	require.ErrorIs(t, err, context.Canceled)
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- first.outsideFence(h.ctx, func() error {
			close(entered)
			<-release
			return nil
		})
	}()
	waitForScenarioSignal(t, entered, "ending waits outside the fence")
	fenceCtx, cancelFence = context.WithTimeout(h.ctx, time.Second)
	defer cancelFence()
	unlock, err := h.mgr.lockSessionTree(fenceCtx, root)
	require.NoError(t, err, "ordinary fence users must pass while the ending waits")
	unlock()
	secondCtx, cancelSecond := context.WithCancel(h.ctx)
	second := make(chan error, 1)
	go func() {
		ending, err := h.mgr.lockTreeEnding(secondCtx, root)
		if ending != nil {
			ending.end()
		}
		second <- err
	}()
	requireEndingHeld(t, h.mgr, root)
	cancelSecond()
	require.ErrorIs(t, <-second, context.Canceled)
	close(release)
	require.NoError(t, <-done)
	first.end()
	last := h.treeEnding(root)
	last.end()
}

func TestScenario_ASecondStopQueuedBehindAStopIsCancelled(t *testing.T) {
	assertQueuedEndingCancelled(t, "/stop")
}

func TestScenario_AKillQueuedBehindAStopIsCancelled(t *testing.T) {
	assertQueuedEndingCancelled(t, "/kill")
}

func TestScenario_AClearQueuedBehindAStopMakesNoNewRoot(t *testing.T) {
	assertQueuedEndingCancelled(t, "/clear")
}

func assertQueuedEndingCancelled(t *testing.T, command string) {
	t.Helper()
	s := newHeldEndingScenario(t, false)
	ending := s.treeEnding(s.root)
	first := lifecycleInput(s.ctx, t, s.mgr, s.root, "/stop")
	second := lifecycleInput(s.ctx, t, s.mgr, s.root, command)
	firstDone := make(chan error, 1)
	go func() { firstDone <- s.mgr.stop(s.ctx, first) }()
	ending.end()
	waitForScenarioSignal(t, s.hold.cancelled, "first stop waits for its runner")
	requireEndingHeld(t, s.mgr, s.root)
	var state string
	require.NoError(t, s.db.QueryRowContext(s.ctx,
		`SELECT state FROM session_inbox WHERE id = ?`, second.ID).Scan(&state))
	require.Equal(t, "pending", state)
	secondEntered := make(chan struct{})
	secondDone := make(chan error, 1)
	go func() {
		close(secondEntered)
		switch command {
		case "/stop":
			secondDone <- s.mgr.stop(s.ctx, second)
		case "/kill":
			secondDone <- s.mgr.kill(s.ctx, second)
		case "/clear":
			_, err := s.mgr.clear(s.ctx, second)
			secondDone <- err
		}
	}()
	waitForScenarioSignal(t, secondEntered, "second ending starts")
	closeOnce(s.hold.release)
	require.NoError(t, <-firstDone)
	require.NoError(t, <-secondDone)
	assert.Equal(t, sessionwire.SessionStatusStopped, s.session(s.root).Status)
	assert.Nil(t, s.session(s.root).KilledAt)
	replacement, err := s.store.ResolveReplacement(s.ctx, s.root)
	require.NoError(t, err)
	assert.Equal(t, s.root, replacement)
	require.NoError(t, s.db.QueryRowContext(s.ctx,
		`SELECT state FROM session_inbox WHERE id = ?`, second.ID).Scan(&state))
	assert.Equal(t, "cancelled", state)
	assert.Equal(t, 1, s.countOutbox(s.root, func(text string) bool {
		return text == sessionstore.StopTerminalContent+"\nCancelled background processes: 0"
	}))
}

func requireEndingHeld(t *testing.T, service *Service, root int64) {
	t.Helper()
	value, exists := service.endings.locks.Load(root)
	require.True(t, exists, "an ending must take its own lock before the fence")
	lock, valid := value.(*sessionTreeLock)
	require.True(t, valid)
	assert.Empty(t, lock.token, "the ending lock remains held across the agent wait")
}
