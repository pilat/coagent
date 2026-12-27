package sessionstore

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

func TestOutputStore_AppendsAndReplaysWithoutMutatingHistory(t *testing.T) {
	store, db, project := newTestStore(t)
	root := sessionstoretest.BareRoot(t, store.db, project, "model", "", nil)
	draft := OutputDraft{SessionID: root, Type: sessionwire.OutputMessage, Content: "first", SourceKey: "first"}
	first, err := store.EnqueueOutput(t.Context(), draft)
	require.NoError(t, err)
	second, err := store.EnqueueOutput(
		t.Context(),
		OutputDraft{SessionID: root, Type: sessionwire.OutputMessage, Content: "second"},
	)
	require.NoError(t, err)
	store = testStore(db)
	draft.Content = "changed"
	replay, err := store.EnqueueOutput(t.Context(), draft)
	require.NoError(t, err)
	assert.True(t, replay.Existing)
	assert.Equal(t, first.OutputID, replay.OutputID)
	assert.Equal(t, "first", replay.Content)
	assert.Less(t, first.OutputID, second.OutputID)
	rows, err := store.ChatOutputs(t.Context(), root, 0, 100)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, "first", rows[0].Content)
	assert.Equal(t, "second", rows[1].Content)
	assert.Equal(t, first.OutputID, rows[0].ID)
}

func TestOutputStore_SkipsSubagents(t *testing.T) {
	ctx := context.Background()
	store, _, projectID := newTestStore(t)
	owned := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", nil)
	ownerless := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", nil)
	child, err := createChild(ctx, store, projectID, owned, owned, "general", "model", "")
	require.NoError(t, err)

	skipped, err := store.EnqueueOutput(
		ctx,
		OutputDraft{SessionID: ownerless, Type: sessionwire.OutputMessage, Content: "x"},
	)
	require.NoError(t, err)
	require.NotNil(t, skipped)
	skipped, err = store.EnqueueOutput(
		ctx,
		OutputDraft{SessionID: child, Type: sessionwire.OutputMessage, Content: "x"},
	)
	require.NoError(t, err)
	assert.Nil(t, skipped)
}

func TestOutputStore_MarkSessionKilledWithOutputCommitsBoth(t *testing.T) {
	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	record := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", nil)
	childID, err := createChild(ctx, store, projectID, record, record, "general", "model", "")
	require.NoError(t, err)
	rootInput, err := enqueueFact(ctx, store, record, sessionwire.InputSourceProcess, "root process", nil)
	require.NoError(t, err)
	childInput, err := enqueueFact(ctx, store, childID, sessionwire.InputSourceSubagent, "child completion", nil)
	require.NoError(t, err)

	output, err := store.MarkSessionKilledWithOutput(ctx, record, 3)
	require.NoError(t, err)
	require.NotNil(t, output)

	var status, outputType, content string
	var cancelledProcesses int
	var killedAt time.Time
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT status, killed_at FROM sessions WHERE id = ?`, record).Scan(&status, &killedAt))
	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT type, content, json_extract(attributes, '$.cancelled_processes')
		FROM session_outbox WHERE id = ?`, output.OutputID,
	).Scan(&outputType, &content, &cancelledProcesses))
	assert.Equal(t, string(sessionwire.SessionStatusKilled), status)
	assert.False(t, killedAt.IsZero())
	assert.Equal(t, string(sessionwire.OutputSessionClosed), outputType)
	assert.Equal(t, "Session killed. Cancelled background processes: 3", content)
	assert.Equal(t, 3, cancelledProcesses)
	assertInputState(t, db, rootInput.ID, sessionwire.InputStateCancelled)
	assertInputState(t, db, childInput.ID, sessionwire.InputStateCancelled)
}

func TestOutputStore_CreatesRootWithLifecycleAndInitialInputAtomically(t *testing.T) {
	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	record, output, err := store.CreateRoot(ctx, RootCreate{
		ProjectID: projectID, Model: "model", Attributes: nil,
		Input: Input{Source: sessionwire.InputSourceUser, Content: "start"}, Name: "project", WorkDir: "/work/project",
	})
	require.NoError(t, err)
	require.NotZero(t, record.ID)
	require.NotZero(t, output.OutputID)

	var outputType, inputContent string
	var episodeStartedAt time.Time
	require.NoError(
		t,
		db.QueryRowContext(ctx, `SELECT type FROM session_outbox WHERE id = ?`, output.OutputID).Scan(&outputType),
	)
	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT raw_content FROM session_inbox WHERE session_id = ?`, record.ID).Scan(&inputContent))
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT episode_started_at FROM sessions WHERE id = ?`, record.ID).Scan(&episodeStartedAt))
	assert.Equal(t, string(sessionwire.OutputSessionOpened), outputType)
	assert.Equal(t, "start", inputContent)
	assert.False(t, episodeStartedAt.IsZero())
}

func TestOutputStore_CreatesRootWithAgentInputAndCreatorWatch(t *testing.T) {
	ctx := t.Context()
	store, db, projectID := newTestStore(t)
	watcher, _, err := store.CreateRoot(ctx, RootCreate{
		ProjectID: projectID, Model: "model", Attributes: nil,
		Name: "project", WorkDir: "/work/project",
	})
	require.NoError(t, err)
	record, output, err := store.CreateRoot(ctx, RootCreate{
		ProjectID: projectID, Model: "model", Attributes: nil,
		Name: "project", WorkDir: "/work/project", Watcher: watcher.ID,
		Input: Input{
			Source: sessionwire.InputSourceAgent, Content: "spawned work",
			Attributes: map[string]any{sessionwire.InputAttributeSenderSessionID: watcher.ID},
		},
	})
	require.NoError(t, err)
	var source, content string
	var sender int64
	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT source, raw_content, json_extract(attributes, '$.sender_session_id')
		FROM session_inbox WHERE session_id = ?`, record.ID).Scan(&source, &content, &sender))
	assert.Equal(t, "agent", source)
	assert.Equal(t, "spawned work", content)
	assert.Equal(t, watcher.ID, sender)
	var rows int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT count(*) FROM session_inbox WHERE session_id = ?`, record.ID).Scan(&rows))
	assert.Equal(t, 1, rows)
	var started, armed, subscribed bool
	var readThrough int64
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT episode_started_at IS NOT NULL FROM sessions WHERE id = ?`, record.ID).Scan(&started))
	assert.True(t, started)
	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT armed, subscribed, read_through FROM session_watches WHERE watcher_id = ? AND target_id = ?`,
		watcher.ID, record.ID).Scan(&armed, &subscribed, &readThrough))
	assert.True(t, armed)
	assert.False(t, subscribed)
	assert.Equal(t, output.OutputID, readThrough)
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT count(*) FROM session_watches WHERE watcher_id = ? AND target_id = ?`,
		watcher.ID, record.ID).Scan(&rows))
	assert.Equal(t, 1, rows)
}

func TestOutputStore_ReplacesRootWithOneLifecycleOutput(t *testing.T) {
	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	old, _, err := store.CreateRoot(ctx, RootCreate{
		ProjectID: projectID, Model: "model", Attributes: nil,
		Name: "project", WorkDir: "/work/project",
	})
	require.NoError(t, err)
	newRecord, output, err := store.ReplaceRoot(ctx, old.ID, "project", "/work/project")
	require.NoError(t, err)
	require.NotZero(t, output.OutputID)

	var oldStatus, outputType string
	var oldID, newID int64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM sessions WHERE id = ?`, old.ID).Scan(&oldStatus))
	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT type, json_extract(attributes, '$.old_session_id'), json_extract(attributes, '$.new_session_id')
		FROM session_outbox WHERE id = ?`, output.OutputID).Scan(&outputType, &oldID, &newID))
	assert.Equal(t, string(sessionwire.SessionStatusTerminating), oldStatus)
	assert.Equal(t, string(sessionwire.OutputSessionReplaced), outputType)
	assert.Equal(t, old.ID, oldID)
	assert.Equal(t, newRecord.ID, newID)
}

func TestOutputStore_ClearInputReplacesRootAndAcknowledgesAtomically(t *testing.T) {
	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	old, _, err := store.CreateRoot(ctx, RootCreate{
		ProjectID: projectID, Model: "model", Attributes: nil,
		Name: "project", WorkDir: "/work/project",
	})
	require.NoError(t, err)
	input, err := enqueueInput(ctx, store, old.ID, sessionwire.InputSourceUser, "/clear")
	require.NoError(t, err)
	newRecord, _, err := store.ReplaceRootForInput(ctx, old.ID, input.ID, "project", "/work/project")
	require.NoError(t, err)

	var state string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT state FROM session_inbox WHERE id = ?`, input.ID).Scan(&state))
	assert.Equal(t, string(sessionwire.InputStateHandled), state)

	rows, err := db.QueryContext(
		ctx,
		`SELECT type, content FROM session_outbox WHERE session_id = ? ORDER BY id`,
		newRecord.ID,
	)
	require.NoError(t, err)
	defer rows.Close()
	var outputs []struct{ kind, content string }
	for rows.Next() {
		var output struct{ kind, content string }
		require.NoError(t, rows.Scan(&output.kind, &output.content))
		outputs = append(outputs, output)
	}
	require.NoError(t, rows.Err())
	require.Equal(t, []struct{ kind, content string }{
		{kind: string(sessionwire.OutputSessionReplaced)},
		{kind: string(sessionwire.OutputMessage), content: "Session cleared."},
	}, outputs)
}

func TestOutputStore_LifecycleInputSetsFenceAndAcknowledgementTogether(t *testing.T) {
	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	record := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", nil)
	input, err := enqueueInput(ctx, store, record, sessionwire.InputSourceUser, "/stop")
	require.NoError(t, err)
	commit, err := store.BeginLifecycleInput(ctx, input.ID, "stop", "⏹ Stopping...")
	require.NoError(t, err)

	var status, inputState, content string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM sessions WHERE id = ?`, record).Scan(&status))
	require.NoError(
		t,
		db.QueryRowContext(ctx, `SELECT state FROM session_inbox WHERE id = ?`, input.ID).Scan(&inputState),
	)
	require.NoError(
		t,
		db.QueryRowContext(ctx, `SELECT content FROM session_outbox WHERE id = ?`, commit.OutputID).Scan(&content),
	)
	assert.Equal(t, string(sessionwire.SessionStatusStopping), status)
	assert.Equal(t, string(sessionwire.InputStateHandled), inputState)
	assert.Equal(t, "⏹ Stopping...", content)
}

// Kill hands the root to boot reconciliation, so its fence is terminating: a
// crash after the fence selects kill cleanup, not an interrupted stop.
func TestOutputStore_KillInputFencesTerminating(t *testing.T) {
	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	record := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", nil)
	input, err := enqueueInput(ctx, store, record, sessionwire.InputSourceUser, "/kill")
	require.NoError(t, err)

	_, err = store.BeginLifecycleInput(ctx, input.ID, "kill", "Stopping session...")
	require.NoError(t, err)

	var status string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM sessions WHERE id = ?`, record).Scan(&status))
	assert.Equal(t, string(sessionwire.SessionStatusTerminating), status)
}

// Boot reconciliation kills a terminating root; without a replacement row it
// must also emit the close output a live Kill would have delivered.
func TestOutputStore_BootReconciliationEmitsCloseWithoutReplacement(t *testing.T) {
	ctx := context.Background()
	store, db, projectID := newTestStore(t)

	killed, _, err := store.CreateRoot(ctx, RootCreate{
		ProjectID: projectID, Model: "model", Attributes: nil,
		Name: "project", WorkDir: "/work/project",
	})
	require.NoError(t, err)
	require.NoError(t, store.UpdateSessionStatus(ctx, killed.ID, sessionwire.SessionStatusTerminating))

	cleared, _, err := store.CreateRoot(ctx, RootCreate{
		ProjectID: projectID, Model: "model", Attributes: nil,
		Name: "project", WorkDir: "/work/project",
	})
	require.NoError(t, err)
	_, _, err = store.ReplaceRoot(ctx, cleared.ID, "project", "/work/project")
	require.NoError(t, err)

	for _, id := range []int64{killed.ID, cleared.ID} {
		_, err = store.MarkSessionKilledWithOutput(ctx, id, 0)
		require.NoError(t, err)
	}

	for _, id := range []int64{killed.ID, cleared.ID} {
		var status string
		var killedAt *time.Time
		require.NoError(
			t,
			db.QueryRowContext(ctx, `SELECT status, killed_at FROM sessions WHERE id = ?`, id).Scan(&status, &killedAt),
		)
		assert.Equal(t, string(sessionwire.SessionStatusKilled), status)
		require.NotNil(t, killedAt)
	}

	rows, err := db.QueryContext(ctx, `SELECT session_id FROM session_outbox WHERE type = 'session_closed'`)
	require.NoError(t, err)
	defer rows.Close()

	closed := make([]int64, 0)
	for rows.Next() {
		var id int64
		require.NoError(t, rows.Scan(&id))
		closed = append(closed, id)
	}

	require.NoError(t, rows.Err())
	assert.Equal(t, []int64{killed.ID}, closed,
		"the mid-kill root closes its surface; the mid-clear root transferred it to its replacement")
}

func TestOutputStore_RejectsAssistantOutputAfterLifecycleFence(t *testing.T) {
	ctx := context.Background()
	store, _, projectID := newTestStore(t)
	record := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", nil)
	require.NoError(t, store.UpdateSessionStatus(ctx, record, sessionwire.SessionStatusStopping))
	_, _, err := appendPublished(ctx, store, record, &transcript.Message{
		Role: "assistant", Content: "late answer",
	}, sessionwire.OutputMessage, "✅ late answer", true)
	require.ErrorIs(t, err, ErrSessionStopping)
}

func TestOutputStore_ResolvesRootReplacementChain(t *testing.T) {
	ctx := context.Background()
	store, _, projectID := newTestStore(t)
	old, _, err := store.CreateRoot(ctx, RootCreate{
		ProjectID: projectID, Model: "model", Attributes: nil,
		Name: "project", WorkDir: "/work/project",
	})
	require.NoError(t, err)
	newRecord, _, err := store.ReplaceRoot(ctx, old.ID, "project", "/work/project")
	require.NoError(t, err)
	_, err = store.MarkSessionKilledWithOutput(ctx, old.ID, 0)
	require.NoError(t, err)

	resolved, err := store.ResolveReplacement(ctx, old.ID)
	require.NoError(t, err)
	assert.Equal(t, newRecord.ID, resolved)
}
