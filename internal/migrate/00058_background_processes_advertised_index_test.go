package migrate

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrate_00058_IndexesAdvertisedProcessesPreservingRows(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, err := OpenDB(ctx, filepath.Join(t.TempDir(), "advertised.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	provider := newProvider(t, db)
	_, err = provider.UpTo(ctx, 57)
	require.NoError(t, err)
	require.False(t, indexExists(t, db, "background_processes", "idx_background_processes_session_advertised"))

	_, err = db.ExecContext(ctx, `INSERT INTO projects (id, work_dir, name) VALUES (1, '/tmp/p', 'p')`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx,
		`INSERT INTO sessions (id, project_id, model, agent_type) VALUES (1, 1, 'm', 'build')`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO background_processes
		(id, session_id, root_session_id, tool_call_id, output_path, deadline_at, created_at, advertised_at,
		state, exit_code, finished_at)
		VALUES ('running', 1, 1, 'call', '/tmp/output', 100, 100, 100, 'running', NULL, NULL),
		('ended', 1, 1, 'call', '/tmp/output', 100, 100, 100, 'failed', 3, 100),
		('foreground', 1, 1, 'call', '/tmp/output', 100, 100, NULL, 'completed', 0, 100)`)
	require.NoError(t, err)
	const processes = `SELECT * FROM background_processes ORDER BY id`
	before := dumpRows(t, db, processes)

	_, err = provider.Up(ctx)
	require.NoError(t, err)
	assert.True(t, indexExists(t, db, "background_processes", "idx_background_processes_session_advertised"))
	assert.Equal(t, before, dumpRows(t, db, processes))
}
