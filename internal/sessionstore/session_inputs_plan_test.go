package sessionstore

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every branch of a SessionInputs page seeks its own partial index below the cursor instead of reading the
// root's whole resolved history.
func TestSessionInputs_EachBranchSeeksItsPartialIndex(t *testing.T) {
	t.Parallel()

	_, db, _ := newTestStore(t)
	rows, err := db.QueryContext(t.Context(), `EXPLAIN QUERY PLAN `+sessionInputsQuery, 1, math.MaxInt64, 51)
	require.NoError(t, err)
	defer rows.Close()

	var details []string
	for rows.Next() {
		var id, parent, ignored int
		var detail string
		require.NoError(t, rows.Scan(&id, &parent, &ignored, &detail))
		details = append(details, detail)
	}
	require.NoError(t, rows.Err())

	for _, index := range []string{
		"idx_session_inbox_pending_fifo", "idx_session_inbox_accepted_session", "idx_session_inbox_resolved_keyed",
	} {
		assert.Contains(t, details, "SEARCH session_inbox USING INDEX "+index+" (session_id=? AND id<?)")
	}
}
