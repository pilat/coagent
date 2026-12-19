package session

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
)

type toolResultFailureStore struct {
	Store
	err error
}

type activationBudgetLedger struct {
	builtin.Budgets
	store    *sessionstore.Store
	protocol *protocolSessionStore
	inputID  int64
}

func (l activationBudgetLedger) ArmBudget(
	ctx context.Context,
	sessionID int64,
	limits sessionwire.BudgetLimits,
) (sessionwire.BudgetChange, error) {
	if l.protocol != nil {
		return l.protocol.armBudget(ctx, sessionID, limits)
	}

	var seconds *int64

	if limits.Duration != nil {
		seconds = new(int64(limits.Duration.Seconds()))
	}

	receipt := budget.ArmedReceipt(limits.CostUSD, limits.Duration)
	record, err := l.store.Arm(ctx, budget.Mutation{
		RootSessionID:   sessionID,
		InputID:         l.inputID,
		CostLimitUSD:    limits.CostUSD,
		DurationSeconds: seconds,
		Receipt:         receipt,
	})
	if err != nil {
		return sessionwire.BudgetChange{}, err
	}

	return sessionwire.BudgetChange{
		Budget: sessionwire.Budget{
			State:      string(record.State),
			Generation: record.Generation,
		},
		Receipt: receipt,
	}, nil
}

func (s *toolResultFailureStore) Commit(
	ctx context.Context,
	c sessionwire.Commit,
) (*sessionwire.CommitResult, error) {
	if len(c.ToolResults) > 0 {
		return nil, s.err
	}

	return s.Store.Commit(ctx, c)
}

func TestToolStep_SuccessfulMutationSpendsGrantBeforeResultCommit(t *testing.T) {
	for _, commitErr := range []error{errors.New("result commit unavailable"), sessionstore.ErrSessionStopping} {
		t.Run(commitErr.Error(), func(t *testing.T) {
			db, store, s := newBoundaryFixture(t, nil)
			protocol := s.store.(*protocolSessionStore)
			s.registry.Register(builtin.NewBudgetTool(activationBudgetLedger{protocol: protocol}, s.id, true))
			require.NoError(t, s.prepareRun(t.Context()))
			queued, err := store.Enqueue(t.Context(), sessionstore.Input{
				SessionID: s.id,
				Source:    sessionwire.InputSourceUser,
				Content:   "/budget one minute",
			})
			require.NoError(t, err)
			_, err = s.boundaryStep(t.Context(), &runState{})
			require.NoError(t, err)
			require.Equal(t, "/budget", s.openCommand)
			calls := []llmwire.ToolCall{{
				ID: "budget-first", Name: tool.IDSetBudget, Arguments: []byte(`{"action":"set","duration":"1m"}`),
			}}
			require.NoError(t, appendTestAssistant(t.Context(), s.ms, &llmwire.Response{ToolCalls: calls}))
			s.store = &toolResultFailureStore{Store: protocol, err: commitErr}
			runErr := s.toolStep(t.Context(), calls)
			require.ErrorIs(t, runErr, commitErr)
			_, err = protocol.armBudget(t.Context(), s.id, sessionwire.BudgetLimits{})
			require.ErrorContains(t, err, "This change requires a current user message beginning with /budget.",
				"a successful mutation cannot authorize a second call")
			record, err := store.Get(t.Context(), s.id)
			require.NoError(t, err)
			require.NotNil(t, record.DurationSeconds)
			assert.Equal(t, int64(60), *record.DurationSeconds)
			_, err = s.finishRun(t.Context(), &runState{}, runErr)
			require.ErrorIs(t, err, commitErr)
			assert.Empty(t, s.openCommand)
			outputs, err := store.ChatOutputs(t.Context(), s.id, 0, 100)
			require.NoError(t, err)
			for _, output := range outputs {
				assert.NotContains(t, output.Content, "was not changed")
			}
			var receipts int
			require.NoError(t, db.QueryRowContext(
				t.Context(),
				"SELECT COUNT(*) FROM session_outbox WHERE session_id = ? AND source_key = ?",
				s.id,
				sessionwire.ActivationAppliedKey(queued.Input.ID),
			).Scan(&receipts))
			assert.Equal(t, 1, receipts)
			s.store = protocol
			calls[0].ID = "budget-second"
			calls[0].Arguments = []byte(`{"action":"set","duration":"2m"}`)
			require.NoError(t, appendTestAssistant(t.Context(), s.ms, &llmwire.Response{ToolCalls: calls}))
			require.NoError(t, s.toolStep(t.Context(), calls))
			messages := s.ms.getMessages()
			require.NotEmpty(t, messages)
			assert.Contains(t, messages[len(messages)-1].Content,
				"This change requires a current user message beginning with /budget.")
			record, err = store.Get(t.Context(), s.id)
			require.NoError(t, err)
			assert.Equal(t, int64(1), record.Generation)
			assert.Equal(t, int64(60), *record.DurationSeconds)
		})
	}
}
