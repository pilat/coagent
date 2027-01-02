package migrate

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrate_00065_KeepsRunsAndHoldsOneExecutionPerItem(t *testing.T) {
	t.Parallel()
	db, provider := projectWithRoot(t, 64)
	_, err := db.ExecContext(t.Context(), runOfOneBlock+`;
		INSERT INTO run_blocks (run_id, block, state, counted, held, output, started_at)
			VALUES (8, 'Lint', 'done', 'round', '["Tests"]', 'kept', 0), (8, 'Lint', 'done', 'now', '[]', '', 0)`)
	require.NoError(t, err)
	const rows = `SELECT id, run_id, block, session_id, state, counted, held, dead_end, output, output_cut, reason,
		errors, errors_cut, exit_status, log, log_bytes, started_at, ended_at FROM run_blocks ORDER BY id`
	before := dumpRows(t, db, rows)

	_, err = provider.UpTo(t.Context(), 65)
	require.NoError(t, err)
	assert.Equal(t, before, dumpRows(t, db, rows))
	assert.Equal(t, 3, rowCount(t, db, "run_blocks WHERE items IS NULL AND group_id IS NULL AND item = 0"))

	insert := func(block, state string, groupID any, item int) error {
		_, err := db.ExecContext(t.Context(), `INSERT INTO run_blocks (run_id, block, state, started_at, group_id, item)
			VALUES (8, ?, ?, 0, ?, ?)`, block, state, groupID, item)
		return err
	}
	require.ErrorContains(t, insert("Tests", "running", nil, 0), "UNIQUE")
	require.NoError(t, insert("Do", "done", 1, 1))
	require.NoError(t, insert("Do", "running", 1, 2))
	require.ErrorContains(t, insert("Do", "running", 1, 2), "UNIQUE")
}
