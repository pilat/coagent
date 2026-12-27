package budget_test

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

type budgetGrant struct {
	RootID  int64
	InputID int64
}

type budgetFixture struct {
	t       *testing.T
	db      *sql.DB
	store   *sessionstore.Store
	svc     budget.Service
	rootID  int64
	inputID int64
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
	input := fGrant(ctx, t, store, root)

	return &budgetFixture{
		t:       t,
		db:      db,
		store:   store,
		svc:     budget.New(store),
		rootID:  root,
		inputID: input.ID,
	}
}

func fGrant(ctx context.Context, t *testing.T, store *sessionstore.Store, rootID int64) *sessionwire.InboxInput {
	t.Helper()

	input, err := store.Enqueue(
		ctx,
		sessionstore.Input{
			SessionID: rootID,
			Source:    sessionwire.InputSourceUser,
			Content:   "/budget five dollars",
		},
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
		RootID:  f.rootID,
		InputID: f.inputID,
	}
}

// Each new grant must give its receipt a distinct input key.
func (f *budgetFixture) newGrant(ctx context.Context) budgetGrant {
	input := fGrant(ctx, f.t, f.store, f.rootID)

	return budgetGrant{
		RootID:  f.rootID,
		InputID: input.ID,
	}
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
			InputID:         grant.InputID,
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
			InputID:       grant.InputID,
			Receipt:       receipt,
		},
	)
	return record, receipt, err
}
