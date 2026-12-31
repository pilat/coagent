package migrate

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const runOfOneBlock = `INSERT INTO pipelines (id, project_id, name, definition, revision, updated_at)
		VALUES (1, 1, 'Test', '{}', 1, 0);
	INSERT INTO runs (id, pipeline_id, definition, inputs, state, started_by, created_at)
		VALUES (8, 1, '{}', '{}', 'running', 'operator', 0);
	INSERT INTO run_blocks (run_id, block, state, started_at) VALUES (8, 'Tests', 'running', 0)`

func TestMigrate_00060_MakesNoRunOfAnExistingRoot(t *testing.T) {
	t.Parallel()
	db, provider := projectWithRoot(t, 59)
	const roots = `SELECT * FROM sessions ORDER BY id`
	before := dumpRows(t, db, roots)

	_, err := provider.UpTo(t.Context(), 60)
	require.NoError(t, err)
	assert.Equal(t, before, dumpRows(t, db, roots))
	assert.Zero(t, rowCount(t, db, "runs")+rowCount(t, db, "run_blocks"))

	_, err = db.ExecContext(t.Context(), runOfOneBlock)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(),
		`INSERT INTO run_blocks (run_id, block, state, started_at) VALUES (8, 'Tests', 'running', 0)`)
	require.ErrorContains(t, err, "UNIQUE", "a block has one execution that counts now")
}
