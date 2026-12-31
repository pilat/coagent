package migrate

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrate_00062_StartsWithoutSchedules(t *testing.T) {
	t.Parallel()
	db, provider := projectWithRoot(t, 61)
	_, err := db.ExecContext(t.Context(), runOfOneBlock)
	require.NoError(t, err)
	_, err = provider.UpTo(t.Context(), 62)
	require.NoError(t, err)
	assert.Zero(t, rowCount(t, db, "pipeline_schedules"))
	assert.Equal(t, 1, rowCount(t, db, "runs"))
	assert.Equal(t, 1, rowCount(t, db, "run_blocks"))
}
