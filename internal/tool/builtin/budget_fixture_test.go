package builtin

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

type testBudgetGrant struct {
	RootID     int64
	ToolCallID string
}

type budgetFixture struct {
	*ledgerFixture
	t      *testing.T
	store  *sessionstore.Store
	grants int
}

func newBudgetFixture(ctx context.Context, t *testing.T) *budgetFixture {
	t.Helper()
	f := newLedgerFixture(ctx, t)
	_, err := f.sessions.Enqueue(ctx, sessionstore.Input{
		SessionID: f.rootID,
		Source:    sessionwire.InputSourceUser,
		Content:   "/budget five dollars",
	})
	require.NoError(t, err)

	return &budgetFixture{
		ledgerFixture: f,
		t:             t,
		store:         f.sessions,
	}
}

func (f *budgetFixture) grant() testBudgetGrant {
	return testBudgetGrant{
		RootID:     f.rootID,
		ToolCallID: "call-budget-1",
	}
}

func (f *budgetFixture) newGrant(ctx context.Context) testBudgetGrant {
	f.grants++
	_, err := f.store.Enqueue(ctx, sessionstore.Input{
		SessionID: f.rootID,
		Source:    sessionwire.InputSourceUser,
		Content:   "/budget five dollars",
	})
	require.NoError(f.t, err)

	return testBudgetGrant{
		RootID:     f.rootID,
		ToolCallID: "call-budget-" + strconv.Itoa(f.grants+1),
	}
}

func (f *budgetFixture) set(
	ctx context.Context,
	grant testBudgetGrant,
	cost *float64,
	duration *time.Duration,
) (*budget.Record, string, error) {
	change, err := f.ledgers.ArmBudget(ctx, grant.RootID, grant.ToolCallID, sessionwire.BudgetLimits{
		CostUSD:  cost,
		Duration: duration,
	})
	if err != nil {
		return nil, "", err
	}

	record, err := f.store.Get(ctx, grant.RootID)

	return record, change.Receipt, err
}

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	encoded, err := json.Marshal(value)
	require.NoError(t, err)

	return encoded
}
