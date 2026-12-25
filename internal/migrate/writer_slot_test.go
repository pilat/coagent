package migrate

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenDB_AWaitingWriterGoesBeforeTheOneThatJustCommitted(t *testing.T) {
	tests := []struct {
		name  string
		write func(ctx context.Context, db *sql.DB) error
	}{
		{
			name: "transaction",
			write: func(ctx context.Context, db *sql.DB) error {
				tx, err := db.BeginTx(ctx, nil)
				if err != nil {
					return err
				}
				defer func() { _ = tx.Rollback() }()

				if _, err := tx.ExecContext(ctx, `INSERT INTO written (id) VALUES (1)`); err != nil {
					return err
				}

				return tx.Commit()
			},
		},
		{
			name: "single statement",
			write: func(ctx context.Context, db *sql.DB) error {
				_, err := db.ExecContext(ctx, `INSERT INTO written (id) VALUES (1)`)

				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				checkWaitingWriter(t, tt.write)
			})
		})
	}
}

func TestOpenDB_ACanceledWaiterLeavesTheLockToTheNextWriter(t *testing.T) {
	db := openWriterDB(t)
	busy, err := db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = busy.Rollback() })

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	_, err = db.BeginTx(ctx, nil)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NoError(t, busy.Rollback())
	requireWritable(t, db)
}

func TestOpenDB_ACanceledTransactionFreesTheLock(t *testing.T) {
	tests := []struct {
		name  string
		write func(ctx context.Context, db *sql.DB) error
	}{
		{
			name: "transaction",
			write: func(ctx context.Context, db *sql.DB) error {
				tx, err := db.BeginTx(ctx, nil)
				if err != nil {
					return err
				}

				return tx.Rollback()
			},
		},
		{
			name: "single statement",
			write: func(ctx context.Context, db *sql.DB) error {
				_, err := db.ExecContext(ctx, `INSERT INTO written (id) VALUES (2)`)

				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openWriterDB(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			tx, err := db.BeginTx(ctx, nil)
			require.NoError(t, err)
			_, err = tx.ExecContext(ctx, `INSERT INTO written (id) VALUES (1)`)
			require.NoError(t, err)
			cancel()

			writerCtx, cancelWriter := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancelWriter()

			require.NoError(t, tt.write(writerCtx, db))
			require.Error(t, tx.Commit())

			var count int
			require.NoError(
				t,
				db.QueryRowContext(t.Context(), `SELECT count(*) FROM written WHERE id = 1`).Scan(&count),
			)
			assert.Zero(t, count)
		})
	}
}

func TestOpenDB_AFailedWriteFreesTheLock(t *testing.T) {
	db := openWriterDB(t)
	_, err := db.ExecContext(t.Context(), `INSERT INTO missing (id) VALUES (1)`)
	require.Error(t, err)
	requireWritable(t, db)

	tx, err := db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	_, err = tx.ExecContext(t.Context(), `INSERT INTO children (parent_id) VALUES (404)`)
	require.NoError(t, err)
	require.Error(t, tx.Commit(), "the deferred foreign key fails the commit")
	requireWritable(t, db)
}

func checkWaitingWriter(t *testing.T, write func(context.Context, *sql.DB) error) {
	t.Helper()

	db := openWriterDB(t)
	busy, err := db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = busy.Rollback() })

	done := make(chan error, 1)
	go func() { done <- write(t.Context(), db) }()
	synctest.Wait()
	// Fake time parks SQLite in its retry sleep across the commit/rebegin gap,
	// even if disk I/O or preemption lets the waiting goroutine run there.
	time.Sleep(300 * time.Millisecond)
	synctest.Wait()
	require.NoError(t, busy.Commit())
	busy, err = db.BeginTx(t.Context(), nil)
	require.NoError(t, err)

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Error("the writer that just committed took the lock past one that was waiting")
		require.NoError(t, busy.Rollback())
		require.NoError(t, <-done)

		return
	}

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	var count int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM written`).Scan(&count))
	assert.Equal(t, 1, count, "the waiting writer's answer is durable and reads bypass the writer")
	require.NoError(t, busy.Rollback())
}

func openWriterDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := OpenDB(t.Context(), filepath.Join(t.TempDir(), "writer.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.ExecContext(t.Context(), `CREATE TABLE written (id INTEGER PRIMARY KEY);
		CREATE TABLE children (parent_id INTEGER REFERENCES written(id) DEFERRABLE INITIALLY DEFERRED)`)
	require.NoError(t, err)

	return db
}

func requireWritable(t *testing.T, db *sql.DB) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	require.NoError(t, tx.Rollback())
}
