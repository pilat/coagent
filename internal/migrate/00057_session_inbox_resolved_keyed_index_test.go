package migrate

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrate_00057_IndexesResolvedKeyedInputsPreservingRows(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, err := OpenDB(ctx, filepath.Join(t.TempDir(), "resolved-keyed.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	provider := newProvider(t, db)
	_, err = provider.UpTo(ctx, 56)
	require.NoError(t, err)
	require.False(t, indexExists(t, db, "session_inbox", "idx_session_inbox_resolved_keyed"))

	_, err = db.ExecContext(ctx, `INSERT INTO projects (id, work_dir, name) VALUES (1, '/tmp/p', 'p')`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx,
		`INSERT INTO sessions (id, project_id, model, agent_type) VALUES (1, 1, 'm', 'build')`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		INSERT INTO session_inbox
			(id, session_id, source, raw_content, received_at, state, resolved_at, resolution_reason, delivery_key)
		VALUES (1, 1, 'user', 'keyed', 100, 'handled', 100, 'command', 'user:k1'),
			(2, 1, 'user', 'unkeyed', 100, 'cancelled', 100, 'stop', NULL)`)
	require.NoError(t, err)
	const inbox = `SELECT id, state, delivery_key FROM session_inbox ORDER BY id`
	before := dumpRows(t, db, inbox)

	_, err = provider.UpTo(ctx, 57)
	require.NoError(t, err)
	assert.True(t, indexExists(t, db, "session_inbox", "idx_session_inbox_resolved_keyed"))
	assert.Equal(t, before, dumpRows(t, db, inbox))
}
