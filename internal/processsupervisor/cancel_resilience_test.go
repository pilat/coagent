package processsupervisor

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestService_CancelSessionsDoesNotCancelSiblingOwner(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	service := newTestService(t, store, nil)

	child := startTestProcess(t, service, testSpec(2), "sleep 30")
	sibling := startTestProcess(t, service, testSpec(3), "sleep 30")

	cancelled, err := service.CancelSessions(ctx, []int64{2}, sessionwire.ProcessIntentSessionStopped)
	require.NoError(t, err)
	assert.Equal(t, 1, cancelled)
	assert.Equal(
		t,
		sessionwire.ProcessStateCancelled,
		waitState(t, store, child.ID, sessionwire.ProcessStateCancelled, 5*time.Second).State,
	)

	siblingRecord, err := store.GetProcess(ctx, sibling.ID)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.ProcessStateRunning, siblingRecord.State)

	err = service.CancelAll(ctx)
	require.NoError(t, err)
}

func TestService_CancelAllJoinsEveryHandleAfterIntentFailure(t *testing.T) {
	ctx := context.Background()
	base := newTestStore(t)
	store := &recordIntentFailStore{Store: base}
	service := newTestService(t, store, nil)

	first := startTestProcess(t, service, testSpec(2), "sleep 30")
	second := startTestProcess(t, service, testSpec(3), "sleep 30")
	store.failID = first.ID

	err := service.CancelAll(ctx)
	require.NoError(t, err)
	assert.Nil(t, service.tracked[first.ID])
	assert.Nil(t, service.tracked[second.ID])
	service.mu.Lock()
	assert.Zero(t, service.live[2])
	assert.Zero(t, service.live[3])
	assert.Zero(t, service.background[2])
	assert.Zero(t, service.background[3])
	assert.Zero(t, service.candidates[2])
	assert.Zero(t, service.candidates[3])
	service.mu.Unlock()
	for _, process := range []sessionwire.Process{first, second} {
		final := waitState(t, base, process.ID, sessionwire.ProcessStateInterrupted, 5*time.Second)
		assert.Equal(t, sessionwire.ProcessIntentDaemonShutdown, final.HostIntent)
	}
}

func TestService_FallbackIntentPreservesCancellationOutcome(t *testing.T) {
	tests := []struct {
		intent sessionwire.ProcessIntent
		state  sessionwire.ProcessState
	}{
		{intent: sessionwire.ProcessIntentSessionStopped, state: sessionwire.ProcessStateCancelled},
		{intent: sessionwire.ProcessIntentSessionKilled, state: sessionwire.ProcessStateCancelled},
		{intent: sessionwire.ProcessIntentAgentCancelled, state: sessionwire.ProcessStateCancelled},
		{intent: sessionwire.ProcessIntentDaemonShutdown, state: sessionwire.ProcessStateInterrupted},
	}

	for _, tt := range tests {
		t.Run(string(tt.intent), func(t *testing.T) {
			ctx := context.Background()
			base := newTestStore(t)
			store := &recordIntentFailStore{Store: base}
			service := newTestService(t, store, nil)
			process := startTestProcess(t, service, testSpec(2), "sleep 30")
			store.failID = process.ID

			cancelled, err := service.CancelProcess(ctx, process.SessionID, process.ID, tt.intent)
			require.NoError(t, err)
			assert.True(t, cancelled)

			final := waitState(t, base, process.ID, tt.state, 5*time.Second)
			assert.Equal(t, tt.intent, final.HostIntent)

			count, err := base.CountTerminalByIntentSince(ctx, 1, tt.intent, time.Time{})
			require.NoError(t, err)
			assert.Equal(t, 1, count)
		})
	}
}

func TestService_FinalizationExcludesLateFallbackIntent(t *testing.T) {
	ctx := context.Background()
	base := newTestStore(t)
	blocked := &blockingFinalizeStore{
		Store: base, entered: make(chan struct{}), release: make(chan struct{}),
	}
	store := &recordIntentFailStore{Store: blocked}
	service := newTestService(t, store, nil)
	process := startTestProcess(t, service, testSpec(2), "true")
	store.failID = process.ID
	<-blocked.entered

	done := make(chan error, 1)
	cancelled := make(chan bool, 1)
	go func() {
		won, err := service.CancelProcess(ctx, process.SessionID, process.ID, sessionwire.ProcessIntentSessionStopped)
		cancelled <- won
		done <- err
	}()

	select {
	case err := <-done:
		t.Fatalf("cancellation crossed an in-flight finalization: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(blocked.release)
	require.NoError(t, <-done)
	assert.False(t, <-cancelled)
	final := waitState(t, base, process.ID, sessionwire.ProcessStateCompleted, 5*time.Second)
	assert.Equal(t, sessionwire.ProcessIntentNone, final.HostIntent)
	assert.Nil(t, service.tracked[process.ID])
	service.mu.Lock()
	assert.Zero(t, service.live[2])
	service.mu.Unlock()
}

func TestService_CancelAllListFailureStillInterruptsEveryHandle(t *testing.T) {
	ctx := context.Background()
	base := newTestStore(t)
	store := listRunningFailStore{Store: base}
	service := newTestService(t, store, nil)
	first := startTestProcess(t, service, testSpec(2), "sleep 30")
	second := startTestProcess(t, service, testSpec(3), "sleep 30")

	err := service.CancelAll(ctx)
	require.NoError(t, err)

	for _, process := range []sessionwire.Process{first, second} {
		final := waitState(t, base, process.ID, sessionwire.ProcessStateInterrupted, 5*time.Second)
		assert.Equal(t, sessionwire.ProcessIntentDaemonShutdown, final.HostIntent)
	}
	assert.Nil(t, service.tracked[first.ID])
	assert.Nil(t, service.tracked[second.ID])
	service.mu.Lock()
	assert.Zero(t, service.live[2])
	assert.Zero(t, service.live[3])
	assert.Zero(t, service.background[2])
	assert.Zero(t, service.background[3])
	assert.Zero(t, service.candidates[2])
	assert.Zero(t, service.candidates[3])
	service.mu.Unlock()
}

func TestService_CancelProcessReadFailurePreservesIntent(t *testing.T) {
	ctx := context.Background()
	base := newTestStore(t)
	store := getProcessFailStore{Store: base}
	service := newTestService(t, store, nil)
	process := startTestProcess(t, service, testSpec(2), "sleep 30")

	cancelled, err := service.CancelProcess(ctx, process.SessionID, process.ID, sessionwire.ProcessIntentSessionStopped)
	require.NoError(t, err)
	assert.True(t, cancelled)

	final := waitState(t, base, process.ID, sessionwire.ProcessStateCancelled, 5*time.Second)
	assert.Equal(t, sessionwire.ProcessIntentSessionStopped, final.HostIntent)
}

func TestService_ScopedListFailureCancelsMatchingHandles(t *testing.T) {
	tests := []struct {
		name   string
		wrap   func(Store) Store
		cancel func(context.Context, *testService) error
	}{
		{
			name: "tree",
			wrap: func(store Store) Store { return listTreeFailStore{Store: store} },
			cancel: func(ctx context.Context, service *testService) error {
				return service.Supervisor.CancelSessions(ctx, []int64{1, 2, 3}, sessionwire.ProcessIntentSessionStopped)
			},
		},
		{
			name: "sessions",
			wrap: func(store Store) Store { return listSessionsFailStore{Store: store} },
			cancel: func(ctx context.Context, service *testService) error {
				return service.Supervisor.CancelSessions(ctx, []int64{2}, sessionwire.ProcessIntentSessionStopped)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			base := newTestStore(t)
			service := newTestService(t, tt.wrap(base), nil)
			matched := startTestProcess(t, service, testSpec(2), "sleep 30")
			sibling := startTestProcess(t, service, testSpec(3), "sleep 30")
			if tt.name == "tree" {
				sibling = startTestProcess(t, service, testProcessSpec{
					SessionID: 4, ToolCallID: "outside", Deadline: time.Minute,
				}, "sleep 30")
			}

			err := tt.cancel(ctx, service)
			require.NoError(t, err)
			final := waitState(t, base, matched.ID, sessionwire.ProcessStateCancelled, 5*time.Second)
			assert.Equal(t, sessionwire.ProcessIntentSessionStopped, final.HostIntent)
			service.mu.Lock()
			assert.Zero(t, service.live[matched.SessionID])
			assert.Zero(t, service.background[matched.SessionID])
			assert.Zero(t, service.candidates[matched.SessionID])
			assert.NotContains(t, service.tracked, matched.ID)
			service.mu.Unlock()

			siblingRecord, err := base.GetProcess(ctx, sibling.ID)
			require.NoError(t, err)
			assert.Equal(t, sessionwire.ProcessStateRunning, siblingRecord.State)
			require.NoError(t, service.CancelAll(ctx))
		})
	}
}
