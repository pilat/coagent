package daemon

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/sessionwire"
)

func grantAgentTurn(t *testing.T, h *harness, sessionID int64, command string) int64 {
	t.Helper()
	server := h.mgr.agents.server
	server.OpenRun(sessionID, agentserver.ModelChoice{
		Model:  "fake-model",
		Client: &scriptedLLM{respond: trivialRespond},
	})
	t.Cleanup(func() { server.CloseRun(sessionID) })
	inserted, err := h.db.ExecContext(h.ctx,
		`INSERT INTO session_inbox (session_id,source,raw_content,received_at) VALUES (?, 'user', ?, ?)`,
		sessionID, command+" change", time.Now().UTC(),
	)
	require.NoError(t, err)
	inputID, err := inserted.LastInsertId()
	require.NoError(t, err)
	agent := h.mgr.agents.of(sessionID)
	result, err := agent.Commit(h.ctx, sessionwire.Commit{
		SessionID: sessionID,
		Accept: []sessionwire.Accept{{
			InputID:    inputID,
			State:      sessionwire.InputStateAccepted,
			Content:    command + " change",
			ModelBound: true,
			LinkRef:    -1,
		}},
	})
	require.NoError(t, err)
	require.Equal(t, command, result.OpenCommand)

	return inputID
}
