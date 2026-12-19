package budget_test

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

type budgetGrant struct {
	RootID     int64
	ToolCallID string
}

// budgetFixture builds the durable budget state behind a session-owned grant.
type budgetFixture struct {
	t      *testing.T
	db     *sql.DB
	store  *sessionstore.Store
	svc    budget.Service
	rootID int64
	grants int
}

func newBudgetFixture(ctx context.Context, t *testing.T) *budgetFixture {
	t.Helper()

	db, err := migrate.OpenDB(ctx, filepath.Join(t.TempDir(), "budget.db"))
	require.NoError(t, err)

	provider, err := migrate.NewProvider(db)
	require.NoError(t, err)
	_, err = provider.Up(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	res, err := db.ExecContext(ctx, `INSERT INTO projects (work_dir, name) VALUES (?, ?)`,
		t.TempDir(), "budget-test")
	require.NoError(t, err)
	projectID, err := res.LastInsertId()
	require.NoError(t, err)

	store := sessionstore.NewStore(db)
	root := sessionstoretest.BareRoot(t, db, projectID, "priced", "", map[string]any{})
	fGrant(ctx, t, store, root)

	return &budgetFixture{t: t, db: db, store: store, svc: budget.New(store), rootID: root}
}

// fGrant enqueues the user turn whose running session would hold the grant.
func fGrant(ctx context.Context, t *testing.T, store *sessionstore.Store, rootID int64) *sessionwire.InboxInput {
	t.Helper()

	input, err := store.Enqueue(
		ctx,
		sessionstore.Input{SessionID: rootID, Source: sessionwire.InputSourceUser, Content: "/budget five dollars"},
	)
	require.NoError(t, err)

	return input.Input
}

// seedCost writes one message row carrying cost, so a later arm captures a
// non-zero baseline.
func (f *budgetFixture) seedCost(ctx context.Context, cost float64) {
	f.t.Helper()

	_, err := f.db.ExecContext(ctx,
		`INSERT INTO messages (session_id, role, content, cost_usd) VALUES (?, 'user', 'seed', ?)`,
		f.rootID, cost)
	require.NoError(f.t, err)
}

func (f *budgetFixture) checkpointContent(ctx context.Context, generation int64) string {
	f.t.Helper()

	var content string
	err := f.db.QueryRowContext(ctx,
		`SELECT content FROM session_outbox WHERE source_key = ?`,
		fmt.Sprintf("budget:%d:checkpoint", generation)).Scan(&content)
	require.NoError(f.t, err)

	return content
}

func (f *budgetFixture) grant() budgetGrant {
	return budgetGrant{
		RootID: f.rootID, ToolCallID: "call-budget-1",
	}
}

// newGrant creates a fresh user turn and call identity.
func (f *budgetFixture) newGrant(ctx context.Context) budgetGrant {
	f.grants++

	fGrant(ctx, f.t, f.store, f.rootID)

	return budgetGrant{
		RootID: f.rootID, ToolCallID: "call-budget-" + strconv.Itoa(f.grants+1),
	}
}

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

func budgetStore(f *budgetFixture) *sessionstore.Store { return f.store }

func (f *budgetFixture) set(
	ctx context.Context,
	grant budgetGrant,
	cost *float64,
	duration *time.Duration,
) (*budget.Record, string, error) {
	var seconds *int64
	receipt := "Budget armed: "
	if cost != nil {
		receipt += fmt.Sprintf("$%.6f additional persisted cost", *cost)
	}
	if duration != nil {
		seconds = new(int64(duration.Seconds()))
		if cost != nil {
			receipt += " or "
		}
		receipt += duration.String() + " wall time"
	}
	record, err := f.store.Arm(
		ctx,
		budget.Mutation{
			RootSessionID:   grant.RootID,
			ToolCallID:      grant.ToolCallID,
			CostLimitUSD:    cost,
			DurationSeconds: seconds,
			Receipt:         receipt,
		},
	)
	return record, receipt, err
}

func (f *budgetFixture) clear(ctx context.Context, grant budgetGrant) (*budget.Record, string, error) {
	const receipt = "Budget cleared"
	record, err := f.store.Clear(
		ctx,
		budget.Mutation{
			RootSessionID: grant.RootID,
			ToolCallID:    grant.ToolCallID,
			Receipt:       receipt,
		},
	)
	return record, receipt, err
}
