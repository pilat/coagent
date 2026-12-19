//nolint:wrapcheck // Tool errors are already model-facing domain errors.; nosemgrep: semgrep.coagent-no-preamble-before-package
package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

const noBudgetActivationMessage = "This change requires a current user message beginning with " + tool.BudgetCommand + "."

var (
	_ tool.Tool               = (*budgetTool)(nil)
	_ tool.ActivationDeclarer = (*budgetTool)(nil)
)

type budgetTool struct {
	store     Budgets
	sessionID int64
	priced    bool
}

type budgetParams struct {
	Action   string   `json:"action"`
	CostUSD  *float64 `json:"cost_usd,omitempty"`
	Duration string   `json:"duration,omitempty"`
}

// NewBudgetTool binds a root checkpoint to its ledger and the run's pricing fact.
func NewBudgetTool(store Budgets, sessionID int64, priced bool) tool.Tool {
	return &budgetTool{
		store:     store,
		sessionID: sessionID,
		priced:    priced,
	}
}

func (t *budgetTool) ID() string { return tool.IDSetBudget }

func (t *budgetTool) ParallelSafe() bool { return false }

func (t *budgetTool) Description() string {
	return "Reads or changes the root session's one-shot cost/wall-time checkpoint. " +
		"action=get is read-only; set and clear require the current real user message to begin with " + tool.BudgetCommand + "."
}

func (t *budgetTool) ActivationCommands() []string { return []string{tool.BudgetCommand} }

func (t *budgetTool) Parameters() json.RawMessage {
	return json.RawMessage(
		`{"type":"object","properties":{"action":{"type":"string","enum":["get","set","clear"]},"cost_usd":{"type":"number"},"duration":{"type":"string"}},"required":["action"]}`,
	)
}

func (t *budgetTool) Execute(ctx context.Context, raw json.RawMessage) (*tool.Result, error) {
	var params budgetParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, fmt.Errorf("invalid parameters: %w", err)
	}

	switch params.Action {
	case "get":
		return t.get(ctx, params)
	case "set":
		return t.set(ctx, params)
	case "clear":
		return t.clear(ctx, params)
	default:
		return nil, errors.New("action must be get, set, or clear")
	}
}

func (t *budgetTool) get(ctx context.Context, params budgetParams) (*tool.Result, error) {
	if params.CostUSD != nil || params.Duration != "" {
		return nil, errors.New("get does not accept limit fields")
	}

	record, found, err := t.store.GetBudget(ctx, t.sessionID)
	if err != nil {
		return nil, err
	}

	if !found {
		return &tool.Result{Output: "No budget is configured."}, nil
	}

	return &tool.Result{Output: renderBudget(record)}, nil
}

func (t *budgetTool) set(ctx context.Context, params budgetParams) (*tool.Result, error) {
	if !t.priced && params.CostUSD != nil {
		return nil, errors.New("cost budget unavailable: the current model has no catalog pricing")
	}

	cost, err := normalizeBudgetCost(params.CostUSD)
	if err != nil {
		return nil, err
	}

	duration, err := parseBudgetDuration(params.Duration)
	if err != nil {
		return nil, err
	}

	if err := requireBudgetGrant(ctx, t.sessionID); err != nil {
		return nil, err
	}

	if cost == nil && duration == nil {
		return nil, errors.New("set requires cost_usd, duration, or both")
	}

	change, err := t.store.ArmBudget(ctx, t.sessionID, tool.CallIDFromContext(ctx), sessionwire.BudgetLimits{
		CostUSD:  cost,
		Duration: duration,
	})
	if err != nil {
		return nil, err
	}

	return &tool.Result{
		Output:         renderBudget(change.Budget),
		DirectMessages: []string{change.Receipt},
	}, nil
}

func (t *budgetTool) clear(ctx context.Context, params budgetParams) (*tool.Result, error) {
	if params.CostUSD != nil || params.Duration != "" {
		return nil, errors.New("clear does not accept limit fields")
	}

	if err := requireBudgetGrant(ctx, t.sessionID); err != nil {
		return nil, err
	}

	change, err := t.store.ClearBudget(ctx, t.sessionID, tool.CallIDFromContext(ctx))
	if err != nil {
		return nil, err
	}

	return &tool.Result{
		Output:         renderBudget(change.Budget),
		DirectMessages: []string{change.Receipt},
	}, nil
}

func requireBudgetGrant(ctx context.Context, sessionID int64) error {
	if !tool.ActivationGranted(ctx, sessionID, tool.IDSetBudget, tool.BudgetCommand) {
		//nolint:staticcheck // Exact user-facing contract includes punctuation.
		return errors.New(noBudgetActivationMessage)
	}

	return nil
}

func renderBudget(budget sessionwire.Budget) string {
	return fmt.Sprintf("Budget %s (generation %d).", budget.State, budget.Generation)
}
