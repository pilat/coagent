package daemon

import (
	"context"
	"errors"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

var _ agentserver.Budgets = agentBudgets{}

// agentBudgets lives in the daemon because pricing checks need its models.
type agentBudgets struct {
	daemon *Service
}

// GetBudget returns found=false without an error when the root has no checkpoint.
func (b agentBudgets) GetBudget(ctx context.Context, rootID int64) (sessionwire.Budget, bool, error) {
	return budgetAnswer(b.daemon.store.Get(ctx, rootID))
}

// ArmBudget requires catalog pricing for the root's currently recorded model when setting a cost limit.
// The row stores whole seconds; the receipt preserves the requested duration.
func (b agentBudgets) ArmBudget(
	ctx context.Context,
	root *sessionwire.SessionRecord,
	inputID int64,
	limits sessionwire.BudgetLimits,
) (sessionwire.BudgetChange, error) {
	model := config.RunningModel(b.daemon.build.Config, root.Model)

	if limits.CostUSD != nil && !b.daemon.models.priced(model) {
		return sessionwire.BudgetChange{}, errors.New(sessionwire.BudgetPricingRefusalText())
	}

	var seconds *int64

	if limits.Duration != nil {
		value := int64(limits.Duration.Seconds())
		seconds = &value
	}

	return applyBudgetChange(ctx, b.daemon.store.Arm, budget.Mutation{
		RootSessionID:   root.ID,
		InputID:         inputID,
		CostLimitUSD:    limits.CostUSD,
		DurationSeconds: seconds,
		Receipt:         budget.ArmedReceipt(limits.CostUSD, limits.Duration),
	})
}

// ClearBudget commits the receipt with the change under the granting input's key.
func (b agentBudgets) ClearBudget(ctx context.Context, rootID, inputID int64) (sessionwire.BudgetChange, error) {
	return applyBudgetChange(ctx, b.daemon.store.Clear, budget.Mutation{
		RootSessionID: rootID,
		InputID:       inputID,
		Receipt:       budget.ClearedReceipt,
	})
}

func budgetAnswer(record *budget.Record, err error) (sessionwire.Budget, bool, error) {
	if errors.Is(err, budget.ErrNotFound) {
		return sessionwire.Budget{}, false, nil
	}

	if err != nil {
		return sessionwire.Budget{}, false, err
	}

	return budgetState(record), true, nil
}

func applyBudgetChange(
	ctx context.Context,
	change func(context.Context, budget.Mutation) (*budget.Record, error),
	mutation budget.Mutation,
) (sessionwire.BudgetChange, error) {
	record, err := change(ctx, mutation)
	if err != nil {
		return sessionwire.BudgetChange{}, err
	}

	return sessionwire.BudgetChange{
		Budget:  budgetState(record),
		Receipt: mutation.Receipt,
	}, nil
}

func budgetState(record *budget.Record) sessionwire.Budget {
	return sessionwire.Budget{
		State:      string(record.State),
		Generation: record.Generation,
	}
}
