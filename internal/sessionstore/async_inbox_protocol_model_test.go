package sessionstore

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

type asyncInboxModelRow struct {
	source sessionwire.InputSource
	state  sessionwire.InputState
}

func TestHarnessModel_AsyncInboxMixedFIFOStopErrorKillAndRestart(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	record := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", nil)

	model := []asyncInboxModelRow{
		{source: sessionwire.InputSourceProcess, state: sessionwire.InputStatePending},
		{source: sessionwire.InputSourceUser, state: sessionwire.InputStatePending},
		{source: sessionwire.InputSourceSubagent, state: sessionwire.InputStatePending},
	}
	process, err := enqueueFact(ctx, store, record, sessionwire.InputSourceProcess, "process", nil)
	require.NoError(t, err)
	user, err := enqueueInput(ctx, store, record, sessionwire.InputSourceUser, "user")
	require.NoError(t, err)
	child, err := enqueueFact(ctx, store, record, sessionwire.InputSourceSubagent, "subagent", nil)
	require.NoError(t, err)
	assertAsyncInboxMatchesModel(t, db, record, model)

	for i, input := range []*sessionwire.InboxInput{process, user, child} {
		head, peekErr := store.PeekPending(ctx, record)
		require.NoError(t, peekErr)
		assert.Equal(t, input.ID, head.ID, "production peek preserves the mixed-source FIFO")
		message, promoteErr := acceptInput(ctx, store, input.ID, input.RawContent)
		require.NoError(t, promoteErr)
		model[i].state = sessionwire.InputStateAccepted
		duplicate, duplicateErr := acceptInput(ctx, store, input.ID, "changed duplicate")
		require.ErrorIs(t, duplicateErr, sessionwire.ErrInputResolved)
		assert.Nil(t, duplicate)
		messages, readErr := store.LoadActiveMessages(ctx, record)
		require.NoError(t, readErr)
		require.Len(t, messages, i+1)
		assert.Equal(t, message.ID, messages[i].ID)
		assertAsyncInboxMatchesModel(t, db, record, model)
	}

	require.NoError(t, store.UpdateSessionStatus(ctx, record, sessionwire.SessionStatusError))
	_, err = enqueueFact(ctx, store, record, sessionwire.InputSourceProcess, "retained error fact", nil)
	require.NoError(t, err)
	model = append(
		model,
		asyncInboxModelRow{source: sessionwire.InputSourceProcess, state: sessionwire.InputStatePending},
	)
	store = testStore(db)
	recoverable, err := store.ListSessionsWithRecoverableInput(ctx)
	require.NoError(t, err)
	assert.NotContains(t, recoverable, record, "async-only error input stays parked")
	_, err = enqueueInput(ctx, store, record, sessionwire.InputSourceUser, "explicit retry")
	require.NoError(t, err)
	model = append(model, asyncInboxModelRow{source: sessionwire.InputSourceUser, state: sessionwire.InputStatePending})
	recoverable, err = store.ListSessionsWithRecoverableInput(ctx)
	require.NoError(t, err)
	assert.Contains(t, recoverable, record)

	count, err := store.CancelPendingInputsForStop(ctx, []int64{record}, "stopped")
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
	model[4].state = sessionwire.InputStateCancelled
	require.NoError(t, store.UpdateSessionStatus(ctx, record, sessionwire.SessionStatusStopped))
	store = testStore(db)
	recoverable, err = store.ListSessionsWithRecoverableInput(ctx)
	require.NoError(t, err)
	assert.NotContains(t, recoverable, record)
	_, err = enqueueInput(ctx, store, record, sessionwire.InputSourceAgent, "explicit resume")
	require.NoError(t, err)
	model = append(
		model,
		asyncInboxModelRow{source: sessionwire.InputSourceAgent, state: sessionwire.InputStatePending},
	)
	recoverable, err = store.ListSessionsWithRecoverableInput(ctx)
	require.NoError(t, err)
	assert.Contains(t, recoverable, record)
	assertAsyncInboxMatchesModel(t, db, record, model)

	require.NoError(t, store.WithTx(ctx, func(tx *sql.Tx) error { return MarkSessionKilledTx(ctx, tx, record) }))
	model[3].state = sessionwire.InputStateCancelled
	model[5].state = sessionwire.InputStateCancelled
	store = testStore(db)
	recoverable, err = store.ListSessionsWithRecoverableInput(ctx)
	require.NoError(t, err)
	assert.NotContains(t, recoverable, record)
	assertAsyncInboxMatchesModel(t, db, record, model)
}

func assertAsyncInboxMatchesModel(
	t *testing.T,
	db *sql.DB,
	sessionID int64,
	model []asyncInboxModelRow,
) {
	t.Helper()

	rows, err := db.QueryContext(context.Background(), `SELECT source, state FROM session_inbox
		WHERE session_id = ? ORDER BY id`, sessionID)
	require.NoError(t, err)
	defer rows.Close()

	var got []asyncInboxModelRow
	for rows.Next() {
		var source, state string
		require.NoError(t, rows.Scan(&source, &state))
		got = append(
			got,
			asyncInboxModelRow{source: sessionwire.InputSource(source), state: sessionwire.InputState(state)},
		)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, model, got)
}
