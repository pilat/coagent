package migrate

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrate_00061_KeepsExistingExecutions(t *testing.T) {
	t.Parallel()
	db, provider := projectWithRoot(t, 60)
	_, err := db.ExecContext(t.Context(), runOfOneBlock)
	require.NoError(t, err)

	_, err = provider.UpTo(t.Context(), 61)
	require.NoError(t, err)
	var block, errors string
	var status sql.NullInt64
	var written int64
	require.NoError(t, db.QueryRowContext(t.Context(), `SELECT block, errors, exit_status, log_bytes FROM run_blocks`).
		Scan(&block, &errors, &status, &written))
	assert.Equal(t, "Tests", block)
	assert.Empty(t, errors)
	assert.False(t, status.Valid)
	assert.Zero(t, written)
}
