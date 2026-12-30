package migrate

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrate_00059_GivesNoProjectAPipeline(t *testing.T) {
	t.Parallel()
	db, provider := projectWithRoot(t, 58)
	const roots = `SELECT * FROM sessions ORDER BY id`
	before := dumpRows(t, db, roots)

	_, err := provider.UpTo(t.Context(), 59)
	require.NoError(t, err)
	assert.Equal(t, before, dumpRows(t, db, roots))
	_, err = db.ExecContext(t.Context(), `INSERT INTO projects (work_dir, name) VALUES ('/tmp/q', 'q')`)
	require.NoError(t, err)
	assert.Zero(t, rowCount(t, db, "pipelines"), "neither an existing nor a new project gets one")
}

// projectWithRoot returns a database at version with one project and one root, as an earlier release left it.
func projectWithRoot(t *testing.T, version int64) (*sql.DB, *goose.Provider) {
	t.Helper()
	db, err := OpenDB(t.Context(), filepath.Join(t.TempDir(), "earlier.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	provider := newProvider(t, db)
	_, err = provider.UpTo(t.Context(), version)
	require.NoError(t, err)
	for _, statement := range []string{
		`INSERT INTO projects (id, work_dir, name) VALUES (1, '/tmp/p', 'p')`,
		`INSERT INTO sessions (id, project_id, model, agent_type) VALUES (7, 1, 'm', 'build')`,
	} {
		_, err = db.ExecContext(t.Context(), statement)
		require.NoError(t, err)
	}
	return db, provider
}

func rowCount(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var rows int
	require.NoError(t, db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM `+table).Scan(&rows))
	return rows
}
