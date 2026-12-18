package processsupervisor

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestStart_CancelledCallLaunchesNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service := newTestService(t, newTestStore(t), nil)
	marker := filepath.Join(t.TempDir(), "started")
	_, err := service.Start(ctx, testSpec(2), func(ctx context.Context) (*exec.Cmd, error) {
		return exec.CommandContext(ctx, "sh", "-c", "touch "+marker), nil
	})
	require.ErrorIs(t, err, context.Canceled)
	assert.NoFileExists(t, marker)
	assert.Empty(t, service.live)
}

func TestStart_KilledSessionLaunchesNothing(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t, newTestStore(t), nil)
	require.NoError(t, service.Supervisor.CancelSessions(ctx, []int64{2}, sessionwire.ProcessIntentSessionKilled))
	marker := filepath.Join(t.TempDir(), "started")
	_, err := service.Start(ctx, testSpec(2), func(ctx context.Context) (*exec.Cmd, error) {
		return exec.CommandContext(ctx, "sh", "-c", "touch "+marker), nil
	})
	require.ErrorIs(t, err, ErrClosed)
	assert.NoFileExists(t, marker)
	assert.Empty(t, service.live)
}

func TestStart_StoppedSessionLaunchesAgain(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t, newTestStore(t), nil)
	require.NoError(t, service.Supervisor.CancelSessions(ctx, []int64{2}, sessionwire.ProcessIntentSessionStopped))
	record := startTestProcess(t, service, testSpec(2), "true")
	waitState(t, service.store, record.ID, sessionwire.ProcessStateCompleted, joinGrace)
}

func TestService_SlotLimitPerSession(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	service := newTestService(t, store, nil)

	spawn := func(ctx context.Context) (*exec.Cmd, error) {
		return exec.CommandContext(ctx, "sleep", "30"), nil
	}

	for range BackgroundProcessLimit {
		_, err := service.Start(ctx, testSpec(2), spawn)
		require.NoError(t, err)
	}

	_, err := service.Start(ctx, testSpec(2), spawn)
	require.ErrorIs(t, err, ErrSlotLimit)

	// A different exact session owns an independent allowance.
	for range BackgroundProcessLimit {
		_, err := service.Start(ctx, testSpec(3), spawn)
		require.NoError(t, err)
	}

	_, err = service.Start(ctx, testSpec(3), spawn)
	require.ErrorIs(t, err, ErrSlotLimit)

	cancelled, err := service.CancelTree(ctx, []int64{1, 2, 3}, sessionwire.ProcessIntentSessionKilled)
	require.NoError(t, err)
	assert.Equal(t, 8, cancelled)

	assert.Eventually(t, func() bool {
		return func() int { service.mu.Lock(); defer service.mu.Unlock(); return service.live[2] }() == 0 &&
			func() int { service.mu.Lock(); defer service.mu.Unlock(); return service.live[3] }() == 0
	}, 10*time.Second, 20*time.Millisecond)
}

func TestService_AdmissionSeparatesCandidateAndBackgroundCapacity(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	service := newTestService(t, store, nil)
	spawn := func(ctx context.Context) (*exec.Cmd, error) {
		return exec.CommandContext(ctx, "sleep", "30"), nil
	}

	for range BackgroundProcessLimit {
		_, err := service.Start(ctx, testSpec(2), spawn)
		require.NoError(t, err)
	}

	candidateSpec := testSpec(2)
	candidateSpec.Advertise = false
	candidate, err := service.Start(ctx, candidateSpec, spawn)
	require.NoError(t, err)
	_, err = service.Start(ctx, candidateSpec, spawn)
	require.ErrorIs(t, err, ErrCandidateLimit)
	require.EqualError(t, err, "foreground candidate limit reached for session")

	advertised, err := service.Advertise(ctx, candidate.ID)
	require.ErrorIs(t, err, ErrSlotLimit)
	assert.False(t, advertised)
	stored, err := store.GetProcess(ctx, candidate.ID)
	require.NoError(t, err)
	assert.Nil(t, stored.AdvertisedAt)

	_, err = service.CancelTree(ctx, []int64{1, 2, 3}, sessionwire.ProcessIntentSessionKilled)
	require.NoError(t, err)
}

func TestService_AdvertisePromotesCandidateAdmissionClass(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	service := newTestService(t, store, nil)
	spawn := func(ctx context.Context) (*exec.Cmd, error) {
		return exec.CommandContext(ctx, "sleep", "30"), nil
	}

	for range BackgroundProcessLimit - 1 {
		_, err := service.Start(ctx, testSpec(2), spawn)
		require.NoError(t, err)
	}
	candidateSpec := testSpec(2)
	candidateSpec.Advertise = false
	candidate, err := service.Start(ctx, candidateSpec, spawn)
	require.NoError(t, err)

	advertised, err := service.Advertise(ctx, candidate.ID)
	require.NoError(t, err)
	assert.True(t, advertised)
	service.mu.Lock()
	assert.Equal(t, BackgroundProcessLimit, service.background[2])
	assert.Zero(t, service.candidates[2])
	assert.Equal(t, admissionBackground, service.tracked[candidate.ID].class)
	service.mu.Unlock()

	_, err = service.CancelTree(ctx, []int64{1, 2, 3}, sessionwire.ProcessIntentSessionKilled)
	require.NoError(t, err)
	assert.Eventually(t, func() bool {
		return func() int { service.mu.Lock(); defer service.mu.Unlock(); return service.live[2] }() == 0
	}, 10*time.Second, 20*time.Millisecond)
}
