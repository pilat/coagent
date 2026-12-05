package sessionstore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
)

// Legacy subagent rows carry a NULL model; one of them must not hide the root's whole tree.
func TestSubagentTree_ListsSubagentWithNullModel(t *testing.T) {
	store, db, projectID := newTestStore(t)
	ctx := t.Context()
	root := sessionstoretest.BareRoot(t, db, projectID, "m", "", nil)

	children := make([]int64, 2)
	for i := range children {
		child, err := store.CreateSubagentSession(ctx, projectID, root, root, "general", "m", "")
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, `INSERT INTO subagent_links (parent_id, child_id, task_call_id, depth, state,
			created_at) VALUES (?, ?, ?, 1, 'running', ?)`, root, child, "task-"+string(rune('a'+i)), time.Now().Unix())
		require.NoError(t, err)
		sessionstoretest.LinkRound(t, db, child, "running", "")
		children[i] = child
	}
	_, err := db.ExecContext(ctx, `UPDATE sessions SET model = NULL WHERE id = ?`, children[0])
	require.NoError(t, err)

	nodes, err := store.SubagentTree(ctx, root)
	require.NoError(t, err)
	require.Len(t, nodes, 2)
	assert.Equal(t, children[0], nodes[0].SessionID)
	assert.Empty(t, nodes[0].Model)
	assert.Equal(t, "m", nodes[1].Model)
}
