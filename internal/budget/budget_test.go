package budget_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
)

// TestBudgetServiceSetClearAndRearm covers the one-shot lifecycle: arm replaces
// the whole limit and bumps the generation; clear releases; re-arm starts fresh.
func TestBudgetServiceSetClearAndRearm(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	f := newBudgetFixture(ctx, t)

	cost := 5.0
	armed, receipt, err := f.set(ctx, f.grant(), &cost, nil)
	require.NoError(t, err)
	assert.Equal(t, budget.Armed, armed.State)
	assert.Equal(t, int64(1), armed.Generation)
	assert.Equal(t, "Budget armed: $5.000000 additional persisted cost", receipt)

	rearmed, receipt2, err := f.set(ctx, f.newGrant(ctx), nil, new(2*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, int64(2), rearmed.Generation, "a re-arm bumps the generation")
	assert.Equal(t, budget.Armed, rearmed.State)
	assert.Nil(t, rearmed.CostLimitUSD, "a re-arm replaces the whole limit")
	assert.Equal(t, "Budget armed: 2h0m0s wall time", receipt2)

	both, bothReceipt, err := f.set(ctx, f.newGrant(ctx), &cost, new(2*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, int64(3), both.Generation)
	assert.Equal(t, "Budget armed: $5.000000 additional persisted cost or 2h0m0s wall time", bothReceipt)

	cleared, clearReceipt, err := f.clear(ctx, f.newGrant(ctx))
	require.NoError(t, err)
	assert.Equal(t, budget.Released, cleared.State)
	assert.Equal(t, "Budget cleared", clearReceipt)

	// Clearing with no budget present still answers the turn.
	_, _, err = f.clear(ctx, f.newGrant(ctx))
	require.NoError(t, err)
}

func TestBudgetServiceAdmit(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	f := newBudgetFixture(ctx, t)
	now := time.Now().UTC()

	require.NoError(t, f.svc.Admit(ctx, f.rootID, now), "no budget admits")

	cost := 5.0
	armed, _, err := f.set(ctx, f.grant(), &cost, nil)
	require.NoError(t, err)
	require.NoError(t, f.svc.Admit(ctx, f.rootID, time.Now().UTC()), "armed admits at a later clock")

	require.Error(t, f.svc.Admit(ctx, f.rootID, armed.ArmedAt.Add(-time.Minute)),
		"a clock predating the baseline must not admit new work")

	_, _, err = budgetStore(f).FireBudget(ctx, f.rootID, armed.Generation, "cost", 6, "fired")
	require.NoError(t, err)
	require.ErrorContains(t, f.svc.Admit(ctx, f.rootID, now), "budget checkpoint fired")

	// A released budget admits regardless of the clock: the early return comes
	// before the baseline check.
	_, err = budgetStore(f).ReleaseBudget(ctx, f.rootID, armed.Generation, "resumed")
	require.NoError(t, err)
	require.NoError(t, f.svc.Admit(ctx, f.rootID, armed.ArmedAt.Add(-time.Minute)))
}

func TestBudgetServiceObserveFirePrecedence(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	armWithDuration := func(t *testing.T, cost *float64, duration time.Duration) *budgetFixture {
		t.Helper()

		f := newBudgetFixture(ctx, t)
		_, _, err := f.set(ctx, f.grant(), cost, &duration)
		require.NoError(t, err)

		return f
	}

	t.Run("below both limits does not fire", func(t *testing.T) {
		t.Parallel()

		f := armWithDuration(t, new(float64(5)), time.Hour)
		f.seedCost(ctx, 1)
		_, fired, err := f.svc.Observe(ctx, f.rootID, 0, time.Now().UTC(), "")
		require.NoError(t, err)
		assert.False(t, fired)
	})

	t.Run("cost crossing fires with the checkpoint receipt", func(t *testing.T) {
		t.Parallel()

		f := newBudgetFixture(ctx, t)
		f.seedCost(ctx, 1.25)
		cost := 5.0
		_, _, err := f.set(ctx, f.grant(), &cost, new(365*24*time.Hour))
		require.NoError(t, err)
		// Delta counts only cost accumulated after the arm baseline: the arm saw
		// 1.25, the observation's own transaction sums 6.25.
		f.seedCost(ctx, 5)
		record, fired, err := f.svc.Observe(
			ctx, f.rootID, 0, time.Now().UTC(), "Working on it.")
		require.NoError(t, err)
		require.Equal(t, budget.Fired, record.State)
		assert.Equal(t, "cost", record.FiredReason)
		assert.True(t, fired, "a crossing Observe reports the fire to its caller")
		require.NotNil(t, record.ObservedCostUSD)
		assert.InDelta(t, 5.0, *record.ObservedCostUSD, 1e-9)
		assert.Contains(t, f.checkpointContent(ctx, record.Generation),
			"Working on it.\n\nBudget checkpoint reached (cost). Persisted cost: $5.000000.")

		// A duplicate observer sees the fired generation and reports it as such.
		f.seedCost(ctx, 3)
		_, fired, err = f.svc.Observe(ctx, f.rootID, 0, time.Now().UTC(), "")
		require.NoError(t, err)
		assert.True(t, fired)
	})

	t.Run("delta exactly at the limit fires", func(t *testing.T) {
		t.Parallel()

		f := newBudgetFixture(ctx, t)
		f.seedCost(ctx, 0.25)
		cost := 5.0
		_, _, err := f.set(ctx, f.grant(), &cost, new(365*24*time.Hour))
		require.NoError(t, err)
		f.seedCost(ctx, 5)
		record, _, err := f.svc.Observe(
			ctx, f.rootID, 0, time.Now().UTC(), "")
		require.NoError(t, err)
		assert.Equal(t, budget.Fired, record.State, "delta == limit must fire")
		assert.NotContains(t, f.checkpointContent(ctx, record.Generation), "prefix must be absent for empty text\n\n")
	})

	t.Run("duration deadline crossed at observation wins over cost", func(t *testing.T) {
		t.Parallel()

		f := armWithDuration(t, new(0.01), time.Hour)
		f.seedCost(ctx, 5)
		armedAt := time.Now().UTC()
		record, fired, err := f.svc.Observe(
			ctx, f.rootID, 0, armedAt.Add(time.Hour), "",
		)
		require.NoError(t, err)
		require.Equal(t, budget.Fired, record.State)
		assert.Equal(t, "duration", record.FiredReason)
		assert.True(t, fired)
	})

	t.Run("cost wins while the duration deadline is still ahead", func(t *testing.T) {
		t.Parallel()

		f := armWithDuration(t, new(0.01), time.Hour)
		f.seedCost(ctx, 5)
		armedAt := time.Now().UTC()
		record, fired, err := f.svc.Observe(
			ctx, f.rootID, 0, armedAt.Add(30*time.Minute), "",
		)
		require.NoError(t, err)
		require.Equal(t, budget.Fired, record.State)
		assert.Equal(t, "cost", record.FiredReason)
		assert.True(t, fired)
	})

	t.Run("released budget stops observing", func(t *testing.T) {
		t.Parallel()

		f := armWithDuration(t, new(float64(5)), time.Hour)
		_, err := budgetStore(f).ReleaseBudget(ctx, f.rootID, 1, "resumed")
		require.NoError(t, err)

		f.seedCost(ctx, 100)
		_, fired, err := f.svc.Observe(ctx, f.rootID, 0, time.Now().UTC(), "")
		require.NoError(t, err)
		assert.False(t, fired)
	})
}
