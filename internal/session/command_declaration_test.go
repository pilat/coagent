package session

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
)

func TestCommandTurn_OnlyDeclaredCommandsHoldLaterInput(t *testing.T) {
	for _, declared := range []bool{false, true} {
		name := "undeclared"
		if declared {
			name = "declared"
		}

		t.Run(name, func(t *testing.T) {
			_, store, s := newBoundaryFixture(t, nil)
			if declared {
				s.registry.Register(builtin.NewBudgetTool(nil, s.id, true))
			}

			require.NoError(t, s.prepareRun(t.Context()))
			for _, text := range []string{"/budget consider a checkpoint", "later input"} {
				_, err := store.Enqueue(t.Context(), sessionstore.Input{
					SessionID: s.id,
					Source:    sessionwire.InputSourceUser,
					Content:   text,
				})
				require.NoError(t, err)
			}

			_, err := s.boundaryStep(t.Context(), &runState{})
			require.NoError(t, err)
			wantCommand := ""
			if declared {
				wantCommand = tool.BudgetCommand
			}

			assert.Equal(t, wantCommand, s.openCommand)
			_, err = s.observeBudget(t.Context())
			require.NoError(t, err)
			assert.Equal(t, wantCommand, s.openCommand)
			_, err = s.boundaryStep(t.Context(), &runState{})
			require.NoError(t, err)
			pending, err := store.ListPending(t.Context(), s.id)
			require.NoError(t, err)
			wantPending := 0
			if declared {
				wantPending = 1
			}

			assert.Len(t, pending, wantPending)
			require.NoError(t, s.closeCommandTurn(t.Context()))
			outputs, err := store.ChatOutputs(t.Context(), s.id, 0, 100)
			require.NoError(t, err)
			if declared {
				require.Len(t, outputs, 1)
				assert.Equal(t, "/budget was not changed", outputs[0].Content)
			} else {
				assert.Empty(t, outputs)
			}
		})
	}
}
