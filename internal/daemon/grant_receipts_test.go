package daemon

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestGatedChanges_ReceiptsBelongToTheirGrantInput(t *testing.T) {
	for _, change := range []string{"mcp", "config", "budget"} {
		for _, earlier := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/earlier=%t", change, earlier), func(t *testing.T) {
				h := newConfigHarness(t)
				root := h.sessionID
				agent := h.mgr.agents.of(root)
				line := sessionwire.Commit{
					SessionID: root,
					ToolOutputs: []sessionwire.ToolOutput{{
						CallID:   "gated-call",
						Messages: []string{"nothing was changed"},
					}},
				}
				if earlier {
					_, err := agent.Commit(h.ctx, line)
					require.NoError(t, err)
				}

				command := tool.ConfigCommand
				if change == "budget" {
					command = tool.BudgetCommand
				}

				grantAgentTurn(t, h.harness, root, command)
				var inputID int64

				err := h.db.QueryRowContext(h.ctx, "SELECT MAX(id) FROM session_inbox WHERE session_id = ?", root).
					Scan(&inputID)
				require.NoError(t, err)
				key := fmt.Sprintf("input:%d:activation:applied", inputID)
				refuseForgedGrantReceipt(t, h.harness, root, key)
				if !earlier {
					_, err := agent.Commit(h.ctx, line)
					require.NoError(t, err)
				}

				want := applyReceiptChange(t, h, change)
				refuseForgedGrantReceipt(t, h.harness, root, key)
				var receipts []outboxRow

				for _, row := range h.outbox(root) {
					if row.SourceKey == key {
						receipts = append(receipts, row)
					}
				}

				require.Len(t, receipts, 1)
				assert.Equal(t, want, receipts[0].Content)
				assert.Equal(t, 1, h.countOutbox(root, func(content string) bool { return content == want }))
			})
		}
	}
}

func refuseForgedGrantReceipt(t *testing.T, h *harness, root int64, key string) {
	t.Helper()
	_, err := h.mgr.agents.of(root).Commit(h.ctx, sessionwire.Commit{
		SessionID: root,
		Outputs: []sessionwire.Output{{
			Type:       sessionwire.OutputMessage,
			Content:    "forged receipt",
			Key:        key,
			MessageRef: -1,
		}},
	})
	require.Error(t, err)
}

func applyReceiptChange(t *testing.T, h *configHarness, change string) string {
	t.Helper()
	agent := h.mgr.agents.of(h.sessionID)

	switch change {
	case "mcp":
		receipt, err := agent.AddMCPServer(h.ctx, h.sessionID, false, sessionwire.MCPServer{
			Name:    "added-server",
			Command: "run",
		})
		require.NoError(t, err)
		_, servers, err := h.mgr.mcpStore.ListAll(h.ctx, h.session(h.sessionID).ProjectID)
		require.NoError(t, err)
		require.Len(t, servers, 1)
		assert.Equal(t, "added-server", servers[0].Name)
		assert.Equal(t, `Added MCP server "added-server" in project scope. Takes effect from the next run.`, receipt)

		return receipt
	case "config":
		result, err := agent.EditConfig(h.ctx, h.sessionID, configEditCandidate)
		require.NoError(t, err)
		assert.Empty(t, result.Refusal)
		pending, err := h.mgr.applier.Ops().LoadPending()
		require.NoError(t, err)
		require.NotNil(t, pending)
		assert.Equal(t, h.sessionID, pending.SessionID)

		return "Config applied — the daemon restarts to load it."
	default:
		duration := time.Minute
		result, err := agent.ArmBudget(h.ctx, h.sessionID, sessionwire.BudgetLimits{Duration: &duration})
		require.NoError(t, err)
		record, err := h.store.Get(h.ctx, h.sessionID)
		require.NoError(t, err)
		assert.Equal(t, budget.Armed, record.State)
		assert.Equal(t, budget.ArmedReceipt(nil, &duration), result.Receipt)

		return result.Receipt
	}
}
