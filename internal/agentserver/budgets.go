package agentserver

import (
	"context"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

// GetBudget leaves the state unset when the checked root has never configured a checkpoint.
func (s *Server) GetBudget(
	ctx context.Context,
	request *agentv1.GetBudgetRequest,
) (*agentv1.GetBudgetResponse, error) {
	root, err := s.rootCaller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	budget, found, err := s.budgets.GetBudget(ctx, root.ID)
	if err != nil {
		return nil, callError(err)
	}

	response := &agentv1.GetBudgetResponse{}

	if found {
		response.Budget = budgetMessage(budget)
	}

	return response, nil
}

// ChangeBudget returns the same receipt that the ledger commits under the checked root.
func (s *Server) ChangeBudget(
	ctx context.Context,
	request *agentv1.ChangeBudgetRequest,
) (*agentv1.ChangeBudgetResponse, error) {
	root, err := s.rootCaller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	var result sessionwire.BudgetChange

	switch change := request.GetChange().(type) {
	case *agentv1.ChangeBudgetRequest_Arm:
		limits := sessionwire.BudgetLimits{}

		if change.Arm != nil {
			limits.CostUSD = change.Arm.CostUsd
		}

		if change.Arm.GetDuration() != nil {
			duration := change.Arm.GetDuration().AsDuration()
			limits.Duration = &duration
		}

		result, err = s.budgets.ArmBudget(ctx, root, request.GetToolCallId(), limits)
	case *agentv1.ChangeBudgetRequest_Clear:
		result, err = s.budgets.ClearBudget(ctx, root.ID, request.GetToolCallId())
	default:
		return nil, connect.Errorf(connect.CodeInvalidArgument, "budget change is required")
	}

	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.ChangeBudgetResponse{
		Budget:  budgetMessage(result.Budget),
		Receipt: result.Receipt,
	}, nil
}

func budgetMessage(budget sessionwire.Budget) *agentv1.Budget {
	return &agentv1.Budget{
		State:      budget.State,
		Generation: budget.Generation,
	}
}
