package builtin

import (
	"context"
	"errors"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (l *testLedgers) GetBudget(ctx context.Context, sessionID int64) (sessionwire.Budget, bool, error) {
	record, err := l.sessions.Get(ctx, sessionID)
	if errors.Is(err, budget.ErrNotFound) {
		return sessionwire.Budget{}, false, nil
	}

	if err != nil {
		return sessionwire.Budget{}, false, err
	}

	return sessionwire.Budget{
		State:      string(record.State),
		Generation: record.Generation,
	}, true, nil
}

func (l *testLedgers) ArmBudget(
	ctx context.Context,
	sessionID int64,
	callID string,
	limits sessionwire.BudgetLimits,
) (sessionwire.BudgetChange, error) {
	var seconds *int64

	if limits.Duration != nil {
		seconds = new(int64(limits.Duration.Seconds()))
	}

	receipt := budget.ArmedReceipt(limits.CostUSD, limits.Duration)
	record, err := l.sessions.Arm(ctx, budget.Mutation{
		RootSessionID:   sessionID,
		ToolCallID:      callID,
		CostLimitUSD:    limits.CostUSD,
		DurationSeconds: seconds,
		Receipt:         receipt,
	})
	if err != nil {
		return sessionwire.BudgetChange{}, err
	}

	l.receipt = receipt

	return sessionwire.BudgetChange{
		Budget: sessionwire.Budget{
			State:      string(record.State),
			Generation: record.Generation,
		},
		Receipt: receipt,
	}, nil
}

func (l *testLedgers) ClearBudget(
	ctx context.Context,
	sessionID int64,
	callID string,
) (sessionwire.BudgetChange, error) {
	record, err := l.sessions.Clear(ctx, budget.Mutation{
		RootSessionID: sessionID,
		ToolCallID:    callID,
		Receipt:       budget.ClearedReceipt,
	})
	if err != nil {
		return sessionwire.BudgetChange{}, err
	}

	l.receipt = budget.ClearedReceipt

	return sessionwire.BudgetChange{
		Budget: sessionwire.Budget{
			State:      string(record.State),
			Generation: record.Generation,
		},
		Receipt: budget.ClearedReceipt,
	}, nil
}
