package sessionstore

import (
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

type runChatFixture struct {
	name       string
	state      string
	status     sessionwire.SessionStatus
	endedAgo   time.Duration
	updatedAgo time.Duration
	pending    bool
	standalone bool
	want       bool
}

func TestChatSessions_LeavesOutSessionsOfRunsLongEnded(t *testing.T) {
	for _, fixture := range []runChatFixture{
		{name: "long ended", state: "succeeded", endedAgo: 48 * time.Hour, updatedAgo: 48 * time.Hour},
		{
			name: "stopped and later stopped session", state: "stopped", status: sessionwire.SessionStatusStopped,
			endedAgo: 48 * time.Hour, updatedAgo: 25 * time.Hour,
		},
		{
			name: "failed", state: "failed", status: sessionwire.SessionStatusError,
			endedAgo: 48 * time.Hour, updatedAgo: 48 * time.Hour,
		},
		{
			name: "pending input", state: "succeeded", endedAgo: 48 * time.Hour,
			updatedAgo: 48 * time.Hour, pending: true, want: true,
		},
		{
			name: "written into", state: "stopped", endedAgo: 48 * time.Hour,
			updatedAgo: time.Hour, want: true,
		},
		{name: "own session", standalone: true, updatedAgo: 48 * time.Hour, want: true},
		{name: "recent run", state: "succeeded", endedAgo: time.Hour, updatedAgo: 48 * time.Hour, want: true},
		{name: "running again", state: "running", updatedAgo: 48 * time.Hour, want: true},
		{
			name: "active session", state: "succeeded", endedAgo: 48 * time.Hour,
			updatedAgo: 48 * time.Hour, status: sessionwire.SessionStatusActive, want: true,
		},
		{
			name: "suspended session", state: "succeeded", endedAgo: 48 * time.Hour,
			updatedAgo: 48 * time.Hour, status: sessionwire.SessionStatusSuspended, want: true,
		},
		{
			name: "stopping session", state: "succeeded", endedAgo: 48 * time.Hour,
			updatedAgo: 48 * time.Hour, status: sessionwire.SessionStatusStopping, want: true,
		},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()
			checkRunChatRetention(t, fixture)
		})
	}
}

func checkRunChatRetention(t *testing.T, fixture runChatFixture) {
	t.Helper()
	store, db, project := newTestStore(t)
	root := seedRunChat(t, store, db, project, fixture)
	assertRunChatListed(t, store, root, fixture.want)
	assertRunChatReadable(t, store, project, root)
	if !fixture.want {
		_, err := store.Enqueue(t.Context(), Input{
			SessionID: root, Source: sessionwire.InputSourceUser, Content: "continue",
		})
		require.NoError(t, err)
		assertRunChatListed(t, store, root, true)
	}
}

func seedRunChat(t *testing.T, store *Store, db *sql.DB, project int64, fixture runChatFixture) int64 {
	t.Helper()
	root := chatTestRoot(t, store, project)
	status := fixture.status
	if status == "" {
		status = sessionwire.SessionStatusCompleted
	}
	if !fixture.standalone {
		seedChatRun(t, db, project, root.ID, fixture)
	}
	if fixture.pending {
		_, err := store.Enqueue(t.Context(), Input{
			SessionID: root.ID, Source: sessionwire.InputSourceProcess, Content: "completion",
		})
		require.NoError(t, err)
	}
	_, err := db.ExecContext(t.Context(), `UPDATE sessions SET status = ?, updated_at = ? WHERE id = ?`,
		status, time.Now().UTC().Add(-fixture.updatedAgo), root.ID)
	require.NoError(t, err)
	return root.ID
}

func seedChatRun(t *testing.T, db *sql.DB, project, root int64, fixture runChatFixture) {
	t.Helper()
	now := time.Now().UTC()
	result, err := db.ExecContext(t.Context(), `INSERT INTO pipelines
		(project_id, name, definition, revision, updated_at) VALUES (?, 'pipeline', '{}', 1, ?)`, project, now)
	require.NoError(t, err)
	pipeline, err := result.LastInsertId()
	require.NoError(t, err)
	var ended any
	if fixture.endedAgo > 0 {
		ended = now.Add(-fixture.endedAgo)
	}
	_, err = db.ExecContext(t.Context(), `INSERT INTO runs
		(id, pipeline_id, definition, inputs, state, started_by, created_at, ended_at)
		VALUES (?, ?, '{}', '{}', ?, 'operator', ?, ?)`, root+1000, pipeline, fixture.state, now.Add(-72*time.Hour), ended)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `INSERT INTO run_blocks
		(run_id, block, session_id, state, started_at) VALUES (?, 'Work', ?, 'done', ?)`, root+1000, root, now)
	require.NoError(t, err)
}

func assertRunChatListed(t *testing.T, store *Store, root int64, want bool) {
	t.Helper()
	entries, err := store.ChatSessions(t.Context())
	require.NoError(t, err)
	var ids []int64
	for _, entry := range entries {
		ids = append(ids, entry.ID)
	}
	assert.Equal(t, want, len(ids) == 1 && ids[0] == root, "listed sessions: %v", ids)
}

func assertRunChatReadable(t *testing.T, store *Store, project, root int64) {
	t.Helper()
	ctx := t.Context()
	require.NoError(t, store.SetSessionTitle(ctx, root, "retained title"))
	record, err := store.GetSession(ctx, root)
	require.NoError(t, err)
	assert.Equal(t, "retained title", record.Attributes[TitleAttribute])
	records, err := store.ListSessions(ctx)
	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.Equal(t, root, records[0].ID)
	projects, err := store.LiveProjects(ctx)
	require.NoError(t, err)
	assert.True(t, projects[project])
	require.NoError(t, store.SetChatFocus(ctx, "operator", "chat", root))
	focus, err := store.ChatFocus(ctx, "operator", "chat")
	require.NoError(t, err)
	assert.Equal(t, root, focus)
	_, _, err = store.ChatEntry(ctx, root, 10)
	require.NoError(t, err)
}
