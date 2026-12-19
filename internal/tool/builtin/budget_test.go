package builtin

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/tool"
)

func TestBudgetTool_KeepsSchemaAndOwnRoot(t *testing.T) {
	t.Parallel()
	f := newBudgetFixture(t.Context(), t)
	instance := NewBudgetTool(f.ledgers, f.rootID, true)
	assert.JSONEq(
		t,
		`{"type":"object","properties":{"action":{"type":"string","enum":["get","set","clear"]},"cost_usd":{"type":"number"},"duration":{"type":"string"}},"required":["action"]}`,
		string(instance.Parameters()),
	)
	result, err := instance.Execute(budgetGrantContext(t.Context(), f.grant()),
		mustJSON(t, map[string]any{"action": "set", "duration": "1m", "session": 999999}))
	require.NoError(t, err)
	assert.Equal(t, []string{"Budget armed: 1m0s wall time"}, result.DirectMessages)
	record, err := f.store.Get(t.Context(), f.rootID)
	require.NoError(t, err)
	assert.Equal(t, budget.Armed, record.State)
}

func budgetGrantContext(ctx context.Context, grant testBudgetGrant) context.Context {
	return tool.WithActivationGrant(tool.WithCallID(ctx, grant.ToolCallID), tool.ActivationGrant{
		SessionID: grant.RootID, ToolIDs: []string{tool.IDSetBudget}, Command: "/budget",
	})
}

// TestBudgetToolAuthorizationAndReceipts pins the activation contract: get is
// free, set/clear need the exact current grant, and receipts are direct output.
//
//nolint:contextcheck // the fixture's store contexts are intentionally per-fixture
func TestBudgetToolAuthorizationAndReceipts(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	f := newBudgetFixture(ctx, t)
	pricedTool := NewBudgetTool(f.ledgers, f.rootID, true)
	toolFor := func(fx *budgetFixture) tool.Tool { return NewBudgetTool(fx.ledgers, fx.rootID, true) }

	authoredCtx := func(grant testBudgetGrant) context.Context {
		return tool.WithActivationGrant(tool.WithCallID(ctx, grant.ToolCallID), tool.ActivationGrant{
			SessionID: grant.RootID, ToolIDs: []string{tool.IDSetBudget}, Command: "/budget",
		})
	}

	t.Run("get needs no grant and reports absence", func(t *testing.T) {
		result, err := pricedTool.Execute(ctx, mustJSON(t, map[string]any{"action": "get"}))
		require.NoError(t, err)
		assert.Equal(t, "No budget is configured.", result.Output)
	})

	t.Run("set without a grant is refused and leaves it pending", func(t *testing.T) {
		cost := 5.0
		_, err := pricedTool.Execute(ctx, mustJSON(t, map[string]any{"action": "set", "cost_usd": cost}))
		require.EqualError(t, err, "This change requires a current user message beginning with /budget.")

		// The grant was not consumed: an authorized retry still arms.
		result, err := pricedTool.Execute(authoredCtx(f.grant()), mustJSON(t, map[string]any{
			"action": "set", "cost_usd": cost,
		}))
		require.NoError(t, err)
		assert.Equal(t, []string{"Budget armed: $5.000000 additional persisted cost"}, result.DirectMessages)
	})

	t.Run("grant identity is checked field by field", func(t *testing.T) {
		f2 := newBudgetFixture(ctx, t)
		f2Tool := toolFor(f2)

		refused := func(t *testing.T, grant tool.ActivationGrant) {
			t.Helper()

			authored := tool.WithActivationGrant(tool.WithCallID(ctx, "wrong-grant"), grant)
			_, err := f2Tool.Execute(authored, mustJSON(t, map[string]any{
				"action": "set", "cost_usd": 1.0,
			}))
			require.EqualError(t, err, "This change requires a current user message beginning with /budget.")
		}

		base := f2.grant()
		refused(t, tool.ActivationGrant{SessionID: f2.rootID, ToolIDs: []string{"other_tool"}, Command: "/budget"})
		refused(t, tool.ActivationGrant{SessionID: f2.rootID, ToolIDs: []string{tool.IDSetBudget}, Command: "/budgetx"})

		wrongSessionCtx := tool.WithActivationGrant(tool.WithCallID(ctx, base.ToolCallID),
			tool.ActivationGrant{
				SessionID: f2.rootID + 1, ToolIDs: []string{tool.IDSetBudget}, Command: "/budget",
			})
		_, err := f2Tool.Execute(wrongSessionCtx, mustJSON(t, map[string]any{
			"action": "set", "cost_usd": 1.0,
		}))
		require.EqualError(t, err, "This change requires a current user message beginning with /budget.")
	})

	t.Run("get rejects limit fields", func(t *testing.T) {
		_, err := pricedTool.Execute(ctx, mustJSON(t, map[string]any{"action": "get", "cost_usd": 1.0}))
		assert.EqualError(t, err, "get does not accept limit fields")
	})

	t.Run("unpriced model refuses cost but allows duration", func(t *testing.T) {
		f2 := newBudgetFixture(ctx, t)
		unpriced := NewBudgetTool(f2.ledgers, f2.rootID, false)

		_, err := unpriced.Execute(authoredCtx(f2.grant()), mustJSON(t, map[string]any{
			"action": "set", "cost_usd": 5.0,
		}))
		require.EqualError(t, err, "cost budget unavailable: the current model has no catalog pricing")

		// The pricing refusal left the grant pending: a corrected call uses it.
		result, err := unpriced.Execute(authoredCtx(f2.grant()), mustJSON(t, map[string]any{
			"action": "set", "duration": "2h",
		}))
		require.NoError(t, err)
		assert.NotEmpty(t, result.DirectMessages)
	})

	t.Run("invalid arguments leave the grant pending", func(t *testing.T) {
		f2 := newBudgetFixture(ctx, t)
		f2Tool := toolFor(f2)

		_, err := f2Tool.Execute(authoredCtx(f2.grant()), mustJSON(t, map[string]any{
			"action": "set", "cost_usd": -1.0,
		}))
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "This change requires a current user message beginning with /budget.")

		_, err = f2Tool.Execute(authoredCtx(f2.grant()), mustJSON(t, map[string]any{
			"action": "set", "duration": "2026-08-27T10:00:00Z",
		}))
		require.Error(t, err)

		// Still pending: the corrected call succeeds with the same grant.
		result, err := f2Tool.Execute(authoredCtx(f2.grant()), mustJSON(t, map[string]any{
			"action": "set", "cost_usd": 3.0,
		}))
		require.NoError(t, err)
		assert.NotEmpty(t, result.DirectMessages)
	})

	t.Run("clear consumes the grant and emits its receipt", func(t *testing.T) {
		f2 := newBudgetFixture(ctx, t)
		cost := 2.0
		_, _, err := f2.set(ctx, f2.grant(), &cost, nil)
		require.NoError(t, err)

		f2Tool := toolFor(f2)
		grant2 := f2.newGrant(ctx)
		result, err := f2Tool.Execute(authoredCtx(grant2), mustJSON(t, map[string]any{
			"action": "clear",
		}))
		require.NoError(t, err)
		assert.Equal(t, []string{"Budget cleared"}, result.DirectMessages)
	})

	t.Run("clear rejects limit fields", func(t *testing.T) {
		f2 := newBudgetFixture(ctx, t)
		_, err := toolFor(f2).Execute(authoredCtx(f2.grant()), mustJSON(t, map[string]any{
			"action": "clear", "duration": "2h",
		}))
		assert.EqualError(t, err, "clear does not accept limit fields")
	})

	t.Run("invalid action is a model-facing error", func(t *testing.T) {
		_, err := pricedTool.Execute(ctx, mustJSON(t, map[string]any{"action": "arm"}))
		assert.EqualError(t, err, "action must be get, set, or clear")
	})

	t.Run("malformed arguments are a model-facing error", func(t *testing.T) {
		_, err := pricedTool.Execute(ctx, json.RawMessage(`{not json`))
		assert.ErrorContains(t, err, "invalid parameters")
	})
}
