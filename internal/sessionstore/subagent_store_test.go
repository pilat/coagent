package sessionstore_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

func newTestSubagentStore(db *sql.DB) subagent.Store {
	return subagent.NewStore(db, testStore(db))
}

func newTestStore(t *testing.T) (*sessionstore.Store, *sql.DB, int64) {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := migrate.OpenDB(context.Background(), dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { releaseFixtureDB(db); _ = db.Close() })

	provider, err := migrate.NewProvider(db)
	require.NoError(t, err)
	_, err = provider.Up(context.Background())
	require.NoError(t, err)

	res, err := db.ExecContext(
		context.Background(),
		`INSERT INTO projects (work_dir, name) VALUES (?, ?)`,
		t.TempDir(), "test",
	)
	require.NoError(t, err)
	projectID, err := res.LastInsertId()
	require.NoError(t, err)

	return testStore(db), db, projectID
}

// seedLink inserts a bare row for tests that exercise a specific ledger state.
func seedLink(t *testing.T, db *sql.DB, parentID, childID int64, taskCallID string) {
	t.Helper()

	_, err := db.ExecContext(
		context.Background(),
		`INSERT INTO subagent_links (parent_id, child_id, task_call_id, blocking, depth, state, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		parentID, childID, taskCallID, false, 0, "spawned", time.Now().UTC().Unix(),
	)
	require.NoError(t, err)
	sessionstoretest.LinkRound(t, db, childID, "spawned", "")
}

func TestStore_CreateSubagentSession_PersistsRootAndModel(t *testing.T) {
	s, _, projectID := newTestStore(t)
	ctx := context.Background()

	parent := sessionstoretest.BareRoot(t, sDB(s), projectID, "parent-model", "", nil)

	childID, err := createChild(ctx, s, projectID, parent, parent, "general", "child-model", "high")
	require.NoError(t, err)
	assert.Positive(t, childID)

	rec, err := s.GetSession(ctx, childID)
	require.NoError(t, err)
	assert.Equal(t, parent, rec.ParentID)
	assert.Equal(t, parent, rec.RootID)
	assert.Equal(t, "general", rec.AgentType)
	assert.Equal(t, "child-model", rec.Model)
	assert.Equal(t, "high", rec.ReasoningLevel)
}

func TestStore_GetChildSessionStats_ByRoot(t *testing.T) {
	s, _, projectID := newTestStore(t)
	ctx := context.Background()

	rootID := sessionstoretest.BareRoot(t, sDB(s), projectID, "m", "", nil)

	root, err := s.GetSession(ctx, rootID)
	require.NoError(t, err)

	c1, _ := createChild(ctx, s, projectID, root.ID, root.ID, "general", "m", "")
	c2, _ := createChild(ctx, s, projectID, c1, root.ID, "general", "m", "")
	require.NoError(t, stepState(ctx, s, c1, 3, sessionwire.SessionStatusCompleted))
	require.NoError(t, stepState(ctx, s, c2, 4, sessionwire.SessionStatusCompleted))

	// A child of an unrelated root must not be counted.
	other := sessionstoretest.BareRoot(t, sDB(s), projectID, "m", "", nil)
	oc, _ := createChild(ctx, s, projectID, other, other, "general", "m", "")
	require.NoError(t, stepState(ctx, s, oc, 99, sessionwire.SessionStatusCompleted))

	count, iters, err := s.GetChildSessionStats(ctx, root.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	assert.Equal(t, 7, iters)
}
