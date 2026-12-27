package sessionstore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestCancelPendingInput_CancelsOnlyItsPendingID(t *testing.T) {
	store, db, project := newTestStore(t)
	root := sessionstoretest.BareRoot(t, db, project, "model", "", nil)
	input, err := enqueueInput(t.Context(), store, root, sessionwire.InputSourceAgent, "cancel this follow-up")
	require.NoError(t, err)
	neighbor, err := enqueueInput(t.Context(), store, root, sessionwire.InputSourceAgent, "keep this follow-up")
	require.NoError(t, err)
	before := time.Now().UTC()
	require.NoError(t, store.CancelPendingInput(t.Context(), input.ID, "sender cancelled"))
	after := time.Now().UTC()
	resolved, err := scanInboxInput(db.QueryRowContext(t.Context(),
		"SELECT "+inboxColumns+" FROM session_inbox WHERE id = ?", input.ID))
	require.NoError(t, err)
	assert.Equal(t, sessionwire.InputStateCancelled, resolved.State)
	assert.Equal(t, "sender cancelled", resolved.ResolutionReason)
	require.NotNil(t, resolved.ResolvedAt)
	assert.False(t, resolved.ResolvedAt.Before(before))
	assert.False(t, resolved.ResolvedAt.After(after))
	assertInputState(t, db, neighbor.ID, sessionwire.InputStatePending)
	require.NoError(t, store.CancelPendingInput(t.Context(), input.ID, "different cancellation"))
	repeated, err := scanInboxInput(db.QueryRowContext(t.Context(),
		"SELECT "+inboxColumns+" FROM session_inbox WHERE id = ?", input.ID))
	require.NoError(t, err)
	assert.Equal(t, resolved, repeated, "a resolved input retains its original resolution")
	require.NoError(t, store.CancelPendingInput(t.Context(), neighbor.ID+1, "absent input"))
	require.EqualError(t, store.CancelPendingInput(t.Context(), neighbor.ID, ""), "empty input cancellation reason")
	assertInputState(t, db, neighbor.ID, sessionwire.InputStatePending)
}

func TestCancelPendingInput_KeepsAnAcceptedInput(t *testing.T) {
	store, db, project := newTestStore(t)
	root := sessionstoretest.BareRoot(t, db, project, "model", "", nil)
	input, err := enqueueInput(t.Context(), store, root, sessionwire.InputSourceAgent, "already running")
	require.NoError(t, err)
	message, err := acceptInput(t.Context(), store, input.ID, input.RawContent)
	require.NoError(t, err)
	before, err := scanInboxInput(db.QueryRowContext(t.Context(),
		"SELECT "+inboxColumns+" FROM session_inbox WHERE id = ?", input.ID))
	require.NoError(t, err)
	require.NoError(t, store.CancelPendingInput(t.Context(), input.ID, "sender cancelled"))
	after, err := scanInboxInput(db.QueryRowContext(t.Context(),
		"SELECT "+inboxColumns+" FROM session_inbox WHERE id = ?", input.ID))
	require.NoError(t, err)
	assert.Equal(t, before, after)
	assert.Equal(t, sessionwire.InputStateAccepted, after.State)
	assert.Equal(t, message.ID, after.AcceptedMessageID)
}
