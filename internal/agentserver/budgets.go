package agentserver

import (
	"context"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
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

	err = s.spendGrant(root.ID, agentv1connect.BudgetServiceChangeBudgetProcedure, func(inputID int64) (bool, error) {
		var changeErr error

		result, changeErr = s.changeBudget(ctx, root, inputID, request)

		return changeErr == nil, changeErr
	})
	if err != nil {
		return nil, err
	}

	return &agentv1.ChangeBudgetResponse{
		Budget:  budgetMessage(result.Budget),
		Receipt: result.Receipt,
	}, nil
}

func (s *Server) changeBudget(
	ctx context.Context,
	root *sessionwire.SessionRecord,
	inputID int64,
	request *agentv1.ChangeBudgetRequest,
) (sessionwire.BudgetChange, error) {
	var result sessionwire.BudgetChange
	var err error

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

		result, err = s.budgets.ArmBudget(ctx, root, inputID, limits)
	case *agentv1.ChangeBudgetRequest_Clear:
		result, err = s.budgets.ClearBudget(ctx, root.ID, inputID)
	default:
		return sessionwire.BudgetChange{}, connect.Errorf(connect.CodeInvalidArgument, "budget change is required")
	}

	return result, callError(err)
}

func budgetMessage(budget sessionwire.Budget) *agentv1.Budget {
	return &agentv1.Budget{
		State:      budget.State,
		Generation: budget.Generation,
	}
}
