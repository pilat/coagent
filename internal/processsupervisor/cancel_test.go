package processsupervisor

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestService_CancelTreeSuppressesAndCounts(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)

	service := newTestService(t, store, nil)

	_, err := service.Start(ctx, testSpec(2),
		func(ctx context.Context) (*exec.Cmd, error) {
			return exec.CommandContext(ctx, "sleep", "30"), nil
		})
	require.NoError(t, err)

	// A process owned outside the tree is untouched by this stop.
	outsideSpec := testSpec(4)
	_, err = service.Start(ctx, outsideSpec,
		func(ctx context.Context) (*exec.Cmd, error) {
			return exec.CommandContext(ctx, "sleep", "30"), nil
		})
	require.NoError(t, err)

	cancelled, err := service.CancelTree(ctx, []int64{1, 2, 3}, sessionwire.ProcessIntentSessionStopped)
	require.NoError(t, err)
	assert.Equal(t, 1, cancelled)

	assert.Eventually(t, func() bool {
		return func() int { service.mu.Lock(); defer service.mu.Unlock(); return service.live[2] }() == 0
	}, 10*time.Second, 20*time.Millisecond)

	inputs, err := processInputs(ctx, store, 2)
	require.NoError(t, err)
	assert.Empty(t, inputs, "cancellation must suppress wake inputs")

	// Cleanup for the outside-tree process.
	_, err = service.CancelTree(ctx, []int64{4}, sessionwire.ProcessIntentSessionKilled)
	require.NoError(t, err)
}

func TestCancellationFixture_ReportsOnlyNewLedgerIntents(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	service := newTestService(t, store, nil)
	process := startTestProcess(t, service, testSpec(2), "sleep 30")
	won, err := store.RecordIntent(ctx, process.ID, sessionwire.ProcessIntentSessionStopped)
	require.NoError(t, err)
	require.True(t, won)

	count, err := service.CancelSessions(ctx, []int64{2}, sessionwire.ProcessIntentSessionStopped)
	require.NoError(t, err)
	assert.Zero(t, count, "a tracked handle is not a newly recorded cancellation")
	final := waitState(t, store, process.ID, sessionwire.ProcessStateCancelled, joinGrace)
	assert.Equal(t, sessionwire.ProcessIntentSessionStopped, final.HostIntent)
	service.mu.Lock()
	assert.Zero(t, service.live[2])
	assert.NotContains(t, service.tracked, process.ID)
	service.mu.Unlock()
}
