package backgroundprocess

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestStore_RejectsOwnerRootMismatch(t *testing.T) {
	store := newTestStore(t)
	record := runningRecord(t, store, 2)
	record.ID = newTestID()
	record.RootSessionID = 2

	err := store.InsertProcess(context.Background(), record)
	require.ErrorContains(t, err, "owner/root mismatch")
}

func TestService_DetachedCancellationFailurePersistsIntent(t *testing.T) {
	ctx := context.Background()
	base := newTestStore(t)
	process := runningRecord(t, base, 2)
	store := &recordIntentFailStore{Store: base, failID: process.ID}
	service := NewService(store)

	cancelled, err := service.RecordCancel(ctx, []int64{2}, sessionwire.ProcessIntentSessionKilled)
	require.ErrorContains(t, err, "injected intent failure")
	assert.Zero(t, cancelled)

	require.NoError(t, service.SettleCancelled(ctx, []int64{2}, sessionwire.ProcessIntentSessionKilled))
	final := waitState(t, base, process.ID, sessionwire.ProcessStateCancelled, 5*time.Second)
	assert.Equal(t, sessionwire.ProcessIntentSessionKilled, final.HostIntent)
}

func TestService_DetachedCancellationRetriesTerminalization(t *testing.T) {
	tests := []struct {
		name              string
		failIntent        bool
		wantCancelErr     bool
		wantFinalizeCalls int
	}{
		{name: "stored intent", wantFinalizeCalls: 3},
		{name: "fallback intent", failIntent: true, wantCancelErr: true, wantFinalizeCalls: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			base := newTestStore(t)
			process := runningRecord(t, base, 2)
			transient := &transientFinalizeStore{
				Store: base, finalizeFailures: 2,
			}
			var store Store = transient
			if tt.failIntent {
				store = &recordIntentFailStore{Store: transient, failID: process.ID}
			}
			service := NewService(store)

			cancelled, err := service.RecordCancel(ctx, []int64{2}, sessionwire.ProcessIntentSessionKilled)
			if tt.wantCancelErr {
				require.ErrorContains(t, err, "injected intent failure")
				assert.Zero(t, cancelled)
			} else {
				require.NoError(t, err)
				assert.Equal(t, 1, cancelled)
			}

			require.NoError(t, service.SettleCancelled(ctx, []int64{2}, sessionwire.ProcessIntentSessionKilled))
			assert.Equal(t, tt.wantFinalizeCalls, transient.finalizeAttempts)
			final := waitState(t, base, process.ID, sessionwire.ProcessStateCancelled, 5*time.Second)
			assert.Equal(t, sessionwire.ProcessIntentSessionKilled, final.HostIntent)
		})
	}
}
