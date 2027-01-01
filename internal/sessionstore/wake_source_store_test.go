package sessionstore

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestWakeSource_AdvertisedProcessIsAWakeSource(t *testing.T) {
	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	sessionID := seedCompletionSession(t, store, db, projectID)

	has, err := store.HasBackgroundWakeSource(ctx, sessionID)
	require.NoError(t, err)
	assert.False(t, has)

	now := time.Now().UTC()
	_, err = db.ExecContext(ctx, `INSERT INTO background_processes
		(id, session_id, root_session_id, tool_call_id, output_path, deadline_at, created_at,
		 advertised_at, state)
		VALUES ('proc-1', ?, ?, 'call-1', '/tmp/out', ?, ?, ?, 'running')`,
		sessionID, sessionID, now.Add(time.Hour), now, now)
	require.NoError(t, err)

	has, err = store.HasBackgroundWakeSource(ctx, sessionID)
	require.NoError(t, err)
	assert.True(t, has)
}

func TestWakeSource_UndeliveredBackgroundLinkStates(t *testing.T) {
	ctx := context.Background()
	store, db, projectID := newTestStore(t)

	for _, state := range []string{"spawned", "running", "completed", "error"} {
		parentID := sessionstoretest.BareRoot(t, store.db, projectID, "m", "", nil)
		parent, err := store.GetSession(ctx, parentID)
		require.NoError(t, err)
		childID, err := createChild(ctx, store, projectID, parent.ID, parent.ID, "general", "m", "")
		require.NoError(t, err)

		_, err = db.ExecContext(ctx, `INSERT INTO subagent_links
			(parent_id, child_id, task_call_id, blocking, depth, state, created_at)
			VALUES (?, ?, ?, 0, 0, ?, ?)`, parent.ID, childID, "task-1", state, time.Now().UTC().Unix())
		require.NoError(t, err)
		sessionstoretest.LinkRound(t, db, childID, state, "")

		has, err := store.HasBackgroundWakeSource(ctx, parent.ID)
		require.NoError(t, err)
		assert.True(t, has, "state %s must be a wake source", state)
	}

	for _, state := range []string{"stopped", "killed"} {
		parent := sessionstoretest.BareRoot(t, store.db, projectID, "m", "", nil)
		childID, err := createChild(ctx, store, projectID, parent, parent, "general", "m", "")
		require.NoError(t, err)

		_, err = db.ExecContext(ctx, `INSERT INTO subagent_links
			(parent_id, child_id, task_call_id, blocking, depth, state, created_at)
			VALUES (?, ?, ?, 0, 0, ?, ?)`, parent, childID, "task-1", state, time.Now().UTC().Unix())
		require.NoError(t, err)
		sessionstoretest.LinkRound(t, db, childID, state, "")

		has, err := store.HasBackgroundWakeSource(ctx, parent)
		require.NoError(t, err)
		assert.False(t, has, "state %s must not be a wake source", state)
	}
}

func TestWakeSource_PendingBackgroundWaitLinkStates(t *testing.T) {
	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	for _, state := range []string{"spawned", "running", "completed", "error", "stopped", "killed"} {
		t.Run(state, func(t *testing.T) {
			parent := sessionstoretest.BareRoot(t, db, projectID, "m", "", nil)
			child, err := createChild(ctx, store, projectID, parent, parent, "general", "m", "")
			require.NoError(t, err)
			_, err = db.ExecContext(ctx, `INSERT INTO subagent_links
				(parent_id, child_id, task_call_id, blocking, depth, state, created_at)
				VALUES (?, ?, ?, 0, 0, ?, ?)`, parent, child, "task-1", state, time.Now().UTC().Unix())
			require.NoError(t, err)
			sessionstoretest.LinkRound(t, db, child, state, "")
			pending, err := store.HasPendingBackgroundWait(ctx, parent)
			require.NoError(t, err)
			assert.Equal(t, state != "stopped" && state != "killed", pending)
		})
	}
}

func TestWakeSource_PendingAsyncInboxIsAWakeSource(t *testing.T) {
	ctx := context.Background()
	store, _, projectID := newTestStore(t)
	sessionID := seedCompletionSession(t, store, nil, projectID)

	_, err := enqueueFact(ctx, store, sessionID, sessionwire.InputSourceProcess, "process done", nil)
	require.NoError(t, err)

	has, err := store.HasBackgroundWakeSource(ctx, sessionID)
	require.NoError(t, err)
	assert.True(t, has)
}
