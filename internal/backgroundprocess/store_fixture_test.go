package backgroundprocess

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

var testIDCounter int

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := migrate.OpenDB(context.Background(),
		filepath.Join(t.TempDir(), "bg.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	return db
}

func newTestStore(t *testing.T) Store {
	t.Helper()

	ctx := context.Background()
	db := newTestDB(t)

	provider, err := migrate.NewProvider(db)
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	_, err = db.ExecContext(ctx,
		`INSERT INTO projects (id, work_dir, name) VALUES (1, '/tmp/p', 'p')`)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO sessions (id, project_id, model, agent_type)
		VALUES (1, 1, 'm', 'build')`)
	require.NoError(t, err)

	for _, id := range []int{2, 3} {
		_, err = db.ExecContext(ctx, `
			INSERT INTO sessions (id, project_id, model, agent_type, parent_id, root_id)
			VALUES (?, 1, 'm', 'general', 1, 1)`, id)
		require.NoError(t, err)
	}

	_, err = db.ExecContext(ctx, `
		INSERT INTO sessions (id, project_id, model, agent_type)
		VALUES (4, 1, 'm', 'build')`)
	require.NoError(t, err)

	return NewStore(db, sessionstore.NewStore(db))
}

func runningRecord(t *testing.T, store Store, sessionID int64) sessionwire.Process {
	t.Helper()

	now := time.Now().UTC().Truncate(time.Second)
	record := sessionwire.Process{
		ID:            newTestID(),
		SessionID:     sessionID,
		RootSessionID: 1,
		ToolCallID:    "call_1",
		OutputPath:    filepath.Join(t.TempDir(), "out.output"),
		Deadline:      now.Add(time.Minute),
		CreatedAt:     now,
		AdvertisedAt:  &now,
		State:         sessionwire.ProcessStateRunning,
	}

	require.NoError(t, store.InsertProcess(context.Background(), record))

	return record
}

func newTestID() string {
	testIDCounter++

	return "bgp_test_" + time.Now().Format("150405.000000000") + "_" +
		string(rune('a'+testIDCounter%26))
}

func seedProcessTestSessions(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(
		ctx,
		`INSERT INTO projects (id, work_dir, name) VALUES (1, '/tmp/p', 'p')`,
	); err != nil {
		return err
	}
	if _, err := db.ExecContext(
		ctx,
		`INSERT INTO sessions (id, project_id, model, agent_type) VALUES (1, 1, 'm', 'build')`,
	); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `INSERT INTO sessions (id, project_id, parent_id, root_id, model, agent_type)
		VALUES (2, 1, 1, 1, 'm', 'general')`)
	return err
}

func waitState(
	t *testing.T,
	store Store,
	id string,
	state sessionwire.ProcessState,
	timeout time.Duration,
) sessionwire.Process {
	t.Helper()

	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		record, err := store.GetProcess(context.Background(), id)
		require.NoError(t, err)

		if record.State == state {
			return record
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Fatalf("process %q did not reach state %q within %s", id, state, timeout)

	return sessionwire.Process{}
}
