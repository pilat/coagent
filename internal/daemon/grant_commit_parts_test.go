package daemon

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

func TestGatedChanges_OtherCommitPartsKeepTheReceiptWritable(t *testing.T) {
	for _, change := range []string{"mcp", "config", "budget"} {
		for _, fire := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/fire=%t", change, fire), func(t *testing.T) {
				h := newConfigHarness(t)
				root := h.sessionID
				agent := h.mgr.agents.of(root)
				grantAgentTurn(t, h.harness, root, tool.BudgetCommand)
				duration := time.Minute
				_, err := agent.ArmBudget(h.ctx, root, sessionwire.BudgetLimits{Duration: &duration})
				require.NoError(t, err)
				command := tool.ConfigCommand
				if change == "budget" {
					command = tool.BudgetCommand
				}

				inputID := grantAgentTurn(t, h.harness, root, command)
				commit := otherReceiptCommitParts(t, h, fire)
				result, err := agent.Commit(h.ctx, commit)
				require.NoError(t, err)
				assert.Equal(t, fire, result.BudgetFired)
				want := applyReceiptChange(t, h, change)
				var receipts []outboxRow

				for _, row := range h.outbox(root) {
					if row.SourceKey == sessionwire.ActivationAppliedKey(inputID) {
						receipts = append(receipts, row)
					}
				}

				require.Len(t, receipts, 1)
				assert.Equal(t, want, receipts[0].Content)
			})
		}
	}
}

func otherReceiptCommitParts(t *testing.T, h *configHarness, fire bool) sessionwire.Commit {
	t.Helper()
	messages, err := h.store.LoadActiveMessages(h.ctx, h.sessionID)
	require.NoError(t, err)
	require.NotEmpty(t, messages)
	var head []int64

	for _, message := range messages {
		head = append(head, message.ID)
	}

	iteration := 3
	streak := 1
	confirmed := messages[0].ID
	todos := json.RawMessage(`[]`)
	observedAt := time.Now().UTC()
	if fire {
		observedAt = observedAt.Add(2 * time.Minute)
	}

	return sessionwire.Commit{
		SessionID: h.sessionID,
		At:        observedAt,
		Messages: []*transcript.Message{{
			Role:    "assistant",
			Content: "candidate",
		}},
		ToolResults: []*transcript.Message{{
			Role:       "tool",
			ToolCallID: "completed-call",
			ToolName:   "read",
			Content:    "result",
		}},
		Replace: &sessionwire.Replace{
			HeadIDs: head,
			Entries: []sessionwire.CompactionEntry{{
				Message: &transcript.Message{
					Role:    "user",
					Content: "summary",
				},
			}},
		},
		ObserveBudget: true,
		Unfired: sessionwire.Parts{
			State: sessionwire.StatePatch{TodoItems: &todos},
		},
		State: sessionwire.StatePatch{
			Iteration: &iteration,
			TodoItems: &todos,
			ContextBaseline: &sessionwire.ContextBaseline{
				Model:        "fake-model",
				PromptTokens: 1,
				MessageCount: 1,
			},
			ClearContextBaseline: true,
			ContextOverhead: &sessionwire.ContextOverhead{
				SystemPrompt: 1,
				Tools:        1,
				MeasuredAt:   observedAt,
			},
			Candidate:           &sessionwire.CandidateChange{NextRef: 0},
			MarkCompletionNudge: true,
			ConfirmedAnswerID:   &confirmed,
			EmptyStopStreak:     &streak,
			ResetContext:        true,
		},
	}
}
