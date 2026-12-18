package sessionstore

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestLatestActivityByProject(t *testing.T) {
	store, db, pid := newTestStore(t)
	ctx := context.Background()
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	pid2 := insertProject(t, db, "/tmp/p2", "p2")
	pid3 := insertProject(t, db, "/tmp/p3", "p3") // no sessions

	add := func(p int64, ts time.Time, killed bool) {
		rec := sessionstoretest.BareRoot(t, store.db, p, "m", "", nil)

		var execErr error
		if killed {
			_, execErr = db.ExecContext(ctx, `UPDATE sessions SET updated_at=?, killed_at=? WHERE id=?`, ts, ts, rec)
		} else {
			_, execErr = db.ExecContext(ctx, `UPDATE sessions SET updated_at=? WHERE id=?`, ts, rec)
		}

		require.NoError(t, execErr)
	}

	// pid: a newer killed session must be excluded in favor of the older live one.
	add(pid, base, true)
	add(pid, base.Add(-time.Hour), false)
	// pid2: every session killed → fall back to the newest killed.
	add(pid2, base.Add(-2*time.Hour), true)

	got, err := store.LatestActivityByProject(ctx, []int64{pid, pid2, pid3})
	require.NoError(t, err)

	require.Contains(t, got, pid)
	assert.True(t, got[pid].Equal(base.Add(-time.Hour)), "killed session excluded")
	require.Contains(t, got, pid2)
	assert.True(t, got[pid2].Equal(base.Add(-2*time.Hour)), "all-killed fallback")

	_, ok := got[pid3]
	assert.False(t, ok, "no-session project absent from map")
}

func TestLatestActivityByProject_Empty(t *testing.T) {
	store, _, _ := newTestStore(t)

	got, err := store.LatestActivityByProject(context.Background(), nil)
	require.NoError(t, err)
	assert.Empty(t, got)
}

// LiveRoots reads the roots the session list shows, with the attributes and update time project listings need.
func TestLiveRoots_ReadsTheSessionListRoots(t *testing.T) {
	t.Parallel()
	store, db, pid := newTestStore(t)
	ctx := t.Context()
	at := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	worktree := sessionstoretest.BareRoot(t, db, pid, "m", "", map[string]any{"repo_root": "/repo"})
	_, err := db.ExecContext(ctx, `UPDATE sessions SET updated_at = ? WHERE id = ?`, at, worktree)
	require.NoError(t, err)
	stopped := sessionstoretest.BareRoot(t, db, pid, "m", "", nil)
	require.NoError(t, store.UpdateSessionStatus(ctx, stopped, sessionwire.SessionStatusStopped))
	killed := sessionstoretest.BareRoot(t, db, pid, "m", "", nil)
	_, err = store.MarkSessionKilledWithOutput(ctx, killed, 0)
	require.NoError(t, err)
	terminating := sessionstoretest.BareRoot(t, db, pid, "m", "", nil)
	_, err = db.ExecContext(ctx, `UPDATE sessions SET status = 'terminating' WHERE id = ?`, terminating)
	require.NoError(t, err)
	_, err = store.CreateSubagentSession(ctx, pid, worktree, worktree, "general", "m", "")
	require.NoError(t, err)

	roots, err := store.LiveRoots(ctx)
	require.NoError(t, err)
	var repos []string
	for _, root := range roots {
		assert.Equal(t, pid, root.ProjectID)
		repo, _ := root.Attributes["repo_root"].(string)
		if repo != "" {
			assert.True(t, root.UpdatedAt.Equal(at), "%v", root.UpdatedAt)
		}
		repos = append(repos, repo)
	}
	assert.ElementsMatch(t, []string{"/repo", ""}, repos, "killed, terminating and subagent sessions are not live")
}

func insertProject(t *testing.T, db *sql.DB, workDir, name string) int64 {
	t.Helper()

	res, err := db.ExecContext(
		context.Background(),
		`INSERT INTO projects (work_dir, name) VALUES (?, ?)`,
		workDir,
		name,
	)
	require.NoError(t, err)
	id, err := res.LastInsertId()
	require.NoError(t, err)

	return id
}
