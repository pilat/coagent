package subagent

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestSubagentStore_AFailedRoundEndsWithItsQueuedMessages(t *testing.T) {
	for _, transition := range []string{"Finalize", "FailStart", "successful Finalize"} {
		t.Run(transition, func(t *testing.T) {
			f := newRoundsFixture(t)
			child := f.spawn(f.parent, "child", false)
			f.enqueue(child, sessionwire.InputSourceUser, "user follow-up")
			f.enqueue(child, sessionwire.InputSourceAgent, "agent follow-up")
			f.enqueue(child, sessionwire.InputSourceProcess, "process fact")
			f.enqueue(child, sessionwire.InputSourceSubagent, "child fact")
			_, err := f.sessions.Enqueue(f.ctx, sessionstore.Input{
				SessionID:  child,
				Source:     sessionwire.InputSourceCallResult,
				Content:    "call result",
				Attributes: map[string]any{"call_id": "nested-call", "tool_id": "task"},
			})
			require.NoError(t, err)

			link, err := func() (*Link, error) {
				if transition == "FailStart" {
					return f.links.FailStart(f.ctx, child, "opening refused")
				}
				return f.links.Finalize(f.ctx, child, transition == "Finalize")
			}()
			require.NoError(t, err)
			failed := transition != "successful Finalize"
			if failed {
				require.NotNil(t, link)
				assert.Equal(t, sessionwire.SubagentStateError, link.State)
				assert.Equal(t, sessionwire.SubagentOutcomeError, link.Outcome)
				assert.Equal(t, "error", f.last(child).endState.String)
			} else {
				assert.Nil(t, link)
				assert.False(t, f.last(child).endState.Valid)
			}
			f.requireAgreement(child)
			rows, err := f.db.QueryContext(f.ctx, `SELECT source, state, resolution_reason FROM session_inbox
				WHERE session_id = ? ORDER BY id`, child)
			require.NoError(t, err)
			defer rows.Close()
			for rows.Next() {
				var source, state string
				var reason sql.NullString
				require.NoError(t, rows.Scan(&source, &state, &reason))
				if failed && (source == "user" || source == "agent") {
					assert.Equal(t, "cancelled", state)
					assert.Equal(t, "subagent failed", reason.String)
					continue
				}
				assert.Equal(t, "pending", state)
				assert.False(t, reason.Valid)
			}
			require.NoError(t, rows.Err())
		})
	}
}
