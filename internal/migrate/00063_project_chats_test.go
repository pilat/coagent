package migrate

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrate_00063_KeepsPipelinesAsTheOperators(t *testing.T) {
	t.Parallel()
	db, provider := projectWithRoot(t, 62)
	_, err := db.ExecContext(t.Context(), runOfOneBlock)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `INSERT INTO pipelines
		(id, project_id, name, definition, revision, updated_at, removed_at)
		VALUES (2, 1, 'Removed', '{}', 3, 0, 1)`)
	require.NoError(t, err)
	runs := dumpRows(t, db, "SELECT * FROM runs ORDER BY id")
	blocks := dumpRows(t, db, "SELECT * FROM run_blocks ORDER BY id")

	_, err = provider.UpTo(t.Context(), 63)
	require.NoError(t, err)
	var chat sql.NullInt64
	var previous sql.NullString
	var savedBy string
	require.NoError(t, db.QueryRowContext(t.Context(), `SELECT j.chat_session_id, p.previous, p.saved_by
		FROM pipelines p JOIN projects j ON j.id = p.project_id WHERE p.id = 1`).Scan(&chat, &previous, &savedBy))
	assert.False(t, chat.Valid)
	assert.False(t, previous.Valid)
	assert.Equal(t, "operator", savedBy)
	var revision, removedAt int
	require.NoError(t, db.QueryRowContext(t.Context(), `SELECT revision, CAST(removed_at AS INTEGER), previous, saved_by
		FROM pipelines WHERE id = 2`).Scan(&revision, &removedAt, &previous, &savedBy))
	assert.Equal(t, 3, revision)
	assert.Equal(t, 1, removedAt)
	assert.False(t, previous.Valid)
	assert.Equal(t, "operator", savedBy)
	assert.Equal(t, runs, dumpRows(t, db, "SELECT * FROM runs ORDER BY id"))
	assert.Equal(t, blocks, dumpRows(t, db, "SELECT * FROM run_blocks ORDER BY id"))
}

func TestMigrate_00063_DeletingAChatLeavesTheProjectRemovable(t *testing.T) {
	t.Parallel()
	db, _ := projectWithRoot(t, 63)
	_, err := db.ExecContext(t.Context(), `UPDATE projects SET chat_session_id = 7 WHERE id = 1`)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `DELETE FROM sessions WHERE id = 7`)
	require.NoError(t, err)
	var chat sql.NullInt64
	require.NoError(t, db.QueryRowContext(t.Context(), `SELECT chat_session_id FROM projects WHERE id = 1`).Scan(&chat))
	assert.False(t, chat.Valid)
	_, err = db.ExecContext(t.Context(), `DELETE FROM projects WHERE id = 1`)
	require.NoError(t, err)
	assert.Zero(t, rowCount(t, db, "projects"))
}
