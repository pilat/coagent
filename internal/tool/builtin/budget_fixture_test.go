package builtin

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

type budgetFixture struct {
	*ledgerFixture
	store *sessionstore.Store
}

func newBudgetFixture(ctx context.Context, t *testing.T) *budgetFixture {
	t.Helper()
	f := newLedgerFixture(ctx, t)

	return &budgetFixture{
		ledgerFixture: f,
		store:         f.sessions,
	}
}

func (f *budgetFixture) set(
	ctx context.Context,
	cost *float64,
	duration *time.Duration,
) (*budget.Record, string, error) {
	change, err := f.ledgers.ArmBudget(ctx, f.rootID, sessionwire.BudgetLimits{
		CostUSD:  cost,
		Duration: duration,
	})
	if err != nil {
		return nil, "", err
	}

	record, err := f.store.Get(ctx, f.rootID)

	return record, change.Receipt, err
}

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	encoded, err := json.Marshal(value)
	require.NoError(t, err)

	return encoded
}
