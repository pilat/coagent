package sessionstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestBudgetStore_TargetedMutationDeliversReceiptToCaller(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, db, project := newTestStore(t)
	caller := chatTestRoot(t, store, project)
	target := chatTestRoot(t, store, project)
	_, err := db.ExecContext(ctx, `INSERT INTO messages (session_id,role,content,cost_usd)
		VALUES (?, 'user', 'caller cost', 50), (?, 'user', 'target cost', 2)`, caller.ID, target.ID)
	require.NoError(t, err)
	for i, action := range []string{"arm", "clear"} {
		mutation := targetedBudgetMutation(caller.ID, target.ID, int64(i+1), action)
		mutate := store.Arm
		if action == "clear" {
			mutation.DurationSeconds = nil
			mutate = store.Clear
		}
		store.TakeWoken()
		record, writeErr := mutate(ctx, mutation)
		require.NoError(t, writeErr)
		assert.Equal(t, target.ID, record.RootSessionID)
		assert.InDelta(t, 2, record.BaselineCostUSD, 1e-9)
		assert.Equal(t, []int64{target.ID}, store.TakeWoken())
		var callerReceipts, targetReceipts int
		key := sessionwire.ActivationAppliedKey(mutation.InputID)

		require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM session_outbox
			WHERE session_id = ? AND source_key = ?`, caller.ID, key).Scan(&callerReceipts))
		require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM session_outbox
			WHERE session_id = ? AND source_key = ?`, target.ID, key).Scan(&targetReceipts))
		assert.Equal(t, 1, callerReceipts)
		assert.Zero(t, targetReceipts)
		_, loadErr := store.Get(ctx, caller.ID)
		require.ErrorIs(t, loadErr, budget.ErrNotFound)
	}
}

func TestBudgetStore_ArmReplacesFiredAndReleasedGenerations(t *testing.T) {
	for _, state := range []budget.State{budget.Fired, budget.Released} {
		t.Run(string(state), func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			store, _, project := newTestStore(t)
			caller := chatTestRoot(t, store, project)
			target := chatTestRoot(t, store, project)
			mutation := targetedBudgetMutation(caller.ID, target.ID, 1, "first")
			armed, err := store.Arm(ctx, mutation)
			require.NoError(t, err)
			fired, _, err := store.FireBudget(ctx, target.ID, armed.Generation, "duration", 0, "checkpoint")
			require.NoError(t, err)
			if state == budget.Released {
				_, err = store.ReleaseBudget(ctx, target.ID, fired.Generation, "resumed")
				require.NoError(t, err)
			}
			before, err := store.Get(ctx, target.ID)
			require.NoError(t, err)
			mutation = targetedBudgetMutation(caller.ID, target.ID, 2, "rearm")
			record, armErr := store.Arm(ctx, mutation)
			require.NoError(t, armErr)
			assert.Equal(t, before.Generation+1, record.Generation)
			assert.Equal(t, budget.Armed, record.State)
		})
	}
}

func TestBudgetStore_RejectsNegativeGrantSession(t *testing.T) {
	t.Parallel()
	store, _, project := newTestStore(t)
	root := chatTestRoot(t, store, project)
	mutation := targetedBudgetMutation(root.ID, root.ID, 1, "invalid")
	mutation.GrantSessionID = -1
	_, err := store.Arm(t.Context(), mutation)
	require.ErrorIs(t, err, budget.ErrConflict)
	mutation.DurationSeconds = nil
	_, err = store.Clear(t.Context(), mutation)
	require.ErrorIs(t, err, budget.ErrConflict)
}

func targetedBudgetMutation(grant, target, inputID int64, label string) budget.Mutation {
	return budget.Mutation{
		RootSessionID:   target,
		GrantSessionID:  grant,
		InputID:         inputID,
		DurationSeconds: new(int64(60)),
		Receipt:         "budget " + label,
	}
}
