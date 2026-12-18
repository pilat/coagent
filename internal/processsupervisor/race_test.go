package processsupervisor

import (
	"context"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestService_StopRacingStartCannotMissProcess(t *testing.T) {
	ctx := context.Background()
	base := newTestStore(t)
	store := &blockingInsertStore{Store: base, reached: make(chan sessionwire.Process, 1), proceed: make(chan struct{})}
	service := newTestService(t, store, nil)
	done := make(chan error, 1)
	var command *exec.Cmd
	go func() {
		_, err := service.Start(ctx, testSpec(2), func(ctx context.Context) (*exec.Cmd, error) {
			command = exec.CommandContext(ctx, "sleep", "30")
			return command, nil
		})
		done <- err
	}()
	record := <-store.reached
	_, err := base.(*fixtureStore).db.ExecContext(ctx, "UPDATE sessions SET status = 'stopping' WHERE id = 1")
	require.NoError(t, err)
	close(store.proceed)
	require.ErrorContains(t, <-done, "session tree is being stopped")
	require.NotNil(t, command.ProcessState)
	require.Error(t, command.Process.Signal(syscall.Signal(0)))
	running, err := base.ListRunning(ctx)
	require.NoError(t, err)
	assert.Empty(t, running)
	assert.NoFileExists(t, record.OutputPath)
	assert.NoFileExists(t, record.OutputPath+".guard")
	service.mu.Lock()
	assert.Zero(t, service.live[2])
	service.mu.Unlock()
}

func TestService_ShutdownRacingInsertCannotMissProcess(t *testing.T) {
	ctx := context.Background()
	store := &blockingInsertStore{
		Store: newTestStore(t), reached: make(chan sessionwire.Process, 1), proceed: make(chan struct{}),
		failRecordIntent: true,
	}
	service := newTestService(t, store, nil)
	startDone := make(chan error, 1)

	go func() {
		_, err := service.Start(ctx, testSpec(2), func(ctx context.Context) (*exec.Cmd, error) {
			return exec.CommandContext(ctx, "sleep", "30"), nil
		})
		startDone <- err
	}()

	record := <-store.reached
	cancelDone := make(chan error, 1)
	go func() {
		cancelDone <- service.CancelAll(ctx)
	}()

	select {
	case err := <-cancelDone:
		t.Fatalf("shutdown returned while an admitted process had not joined: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(store.proceed)
	require.ErrorIs(t, <-startDone, ErrClosed)
	require.NoError(t, <-cancelDone)
	final := waitState(t, store, record.ID, sessionwire.ProcessStateInterrupted, 5*time.Second)
	assert.Equal(t, sessionwire.ProcessIntentDaemonShutdown, final.HostIntent)
	service.mu.Lock()
	assert.Zero(t, service.background[record.SessionID])
	assert.Zero(t, service.candidates[record.SessionID])
	assert.NotContains(t, service.tracked, record.ID)
	service.mu.Unlock()

	assert.Eventually(t, func() bool {
		return func() int { service.mu.Lock(); defer service.mu.Unlock(); return service.live[2] }() == 0
	}, 5*time.Second, 20*time.Millisecond)
}

func TestService_ShutdownRacingFastInsertInterruptsBeforeSupervision(t *testing.T) {
	ctx := context.Background()
	store := &blockingInsertStore{
		Store: newTestStore(t), reached: make(chan sessionwire.Process, 1), proceed: make(chan struct{}),
		failRecordIntent: true,
	}
	service := newTestService(t, store, nil)
	startDone := make(chan error, 1)

	go func() {
		_, err := service.Start(ctx, testSpec(2), func(ctx context.Context) (*exec.Cmd, error) {
			return exec.CommandContext(ctx, "true"), nil
		})
		startDone <- err
	}()

	record := <-store.reached
	cancelDone := make(chan error, 1)
	go func() {
		err := service.CancelAll(ctx)
		cancelDone <- err
	}()
	require.Eventually(t, func() bool {
		return service.admissionClosed()
	}, time.Second, 10*time.Millisecond)

	close(store.proceed)
	require.ErrorIs(t, <-startDone, ErrClosed)
	require.NoError(t, <-cancelDone)
	final := waitState(t, store, record.ID, sessionwire.ProcessStateInterrupted, 5*time.Second)
	assert.Equal(t, sessionwire.ProcessIntentDaemonShutdown, final.HostIntent)
	service.mu.Lock()
	assert.Zero(t, service.live[record.SessionID])
	assert.Zero(t, service.background[record.SessionID])
	assert.Zero(t, service.candidates[record.SessionID])
	assert.NotContains(t, service.tracked, record.ID)
	service.mu.Unlock()
}
