package sessionstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewestRoot_FollowsLongChainsAndPermitsAKilledLastRoot(t *testing.T) {
	for _, killed := range []bool{false, true} {
		name := "live last root"
		if killed {
			name = "killed last root"
		}
		t.Run(name, func(t *testing.T) {
			store, _, project := newTestStore(t)
			first := chatTestRoot(t, store, project)
			last := first
			for range 17 {
				next, _, err := store.ReplaceRoot(t.Context(), last.ID, "test", "/project")
				require.NoError(t, err)
				last = next
			}
			if killed {
				_, err := store.MarkSessionKilledWithOutput(t.Context(), last.ID, 0)
				require.NoError(t, err)
			}
			root, err := store.NewestRoot(t.Context(), first.ID)
			require.NoError(t, err)
			assert.Equal(t, last.ID, root.ID)
			assert.Equal(t, killed, root.KilledAt != nil)
			_, err = store.ResolveReplacement(t.Context(), first.ID)
			require.EqualError(t, err, "session replacement chain too deep")
			_, err = store.ReplacementChain(t.Context(), first.ID)
			require.EqualError(t, err, "session replacement chain too deep")
		})
	}
}

func TestNewestRoot_RefusesACycle(t *testing.T) {
	store, db, project := newTestStore(t)
	first := chatTestRoot(t, store, project)
	_, _, err := store.ReplaceRoot(t.Context(), first.ID, "test", "/project")
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `UPDATE session_outbox SET session_id = ?
		WHERE type = 'session_replaced' AND json_extract(attributes, '$.old_session_id') = ?`, first.ID, first.ID)
	require.NoError(t, err)
	root, err := store.NewestRoot(t.Context(), first.ID)
	require.EqualError(t, err, "session replacement cycle")
	assert.Nil(t, root)
}
