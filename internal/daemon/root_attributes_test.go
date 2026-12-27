package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRootCreationWithoutAttributesStoresAnEmptyObject(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	id, err := h.mgr.CreateSession(h.ctx, h.projectID, "", "fake-model", nil)
	require.NoError(t, err)
	var attributes string
	require.NoError(t, h.db.QueryRowContext(h.ctx,
		"SELECT attributes FROM sessions WHERE id = ?", id).Scan(&attributes))
	assert.Equal(t, "{}", attributes)
}
