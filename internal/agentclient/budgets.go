package agentclient

import (
	"context"

	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

// GetBudget distinguishes an absent checkpoint from one that has been cleared or released.
func (c *Client) GetBudget(ctx context.Context, sessionID int64) (sessionwire.Budget, bool, error) {
	response, err := c.budgets.GetBudget(ctx, &agentv1.GetBudgetRequest{SessionId: sessionID})
	if err != nil {
		return sessionwire.Budget{}, false, restoreError(err)
	}

	return budgetState(response.GetBudget()), response.GetBudget() != nil, nil
}

// ArmBudget sends the original duration so the server can preserve its fractional receipt.
func (c *Client) ArmBudget(
	ctx context.Context,
	sessionID int64,
	callID string,
	limits sessionwire.BudgetLimits,
) (sessionwire.BudgetChange, error) {
	arm := &agentv1.BudgetLimits{CostUsd: limits.CostUSD}

	if limits.Duration != nil {
		arm.Duration = durationpb.New(*limits.Duration)
	}

	response, err := c.budgets.ChangeBudget(ctx, &agentv1.ChangeBudgetRequest{
		SessionId:  sessionID,
		ToolCallId: callID,
		Change:     &agentv1.ChangeBudgetRequest_Arm{Arm: arm},
	})
	if err != nil {
		return sessionwire.BudgetChange{}, restoreError(err)
	}

	return budgetChange(response), nil
}

// ClearBudget returns the receipt committed by the server under this exact call id.
func (c *Client) ClearBudget(
	ctx context.Context,
	sessionID int64,
	callID string,
) (sessionwire.BudgetChange, error) {
	response, err := c.budgets.ChangeBudget(ctx, &agentv1.ChangeBudgetRequest{
		SessionId:  sessionID,
		ToolCallId: callID,
		Change:     &agentv1.ChangeBudgetRequest_Clear{Clear: &emptypb.Empty{}},
	})
	if err != nil {
		return sessionwire.BudgetChange{}, restoreError(err)
	}

	return budgetChange(response), nil
}

func budgetState(message *agentv1.Budget) sessionwire.Budget {
	return sessionwire.Budget{
		State:      message.GetState(),
		Generation: message.GetGeneration(),
	}
}

func budgetChange(response *agentv1.ChangeBudgetResponse) sessionwire.BudgetChange {
	return sessionwire.BudgetChange{
		Budget:  budgetState(response.GetBudget()),
		Receipt: response.GetReceipt(),
	}
}
