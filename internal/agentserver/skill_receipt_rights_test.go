package agentserver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestCommit_SkillReceiptsRequireAHumanSkillCommandOnARoot(t *testing.T) {
	for _, test := range []struct {
		name    string
		source  sessionwire.InputSource
		text    string
		state   sessionwire.InputState
		child   bool
		allowed bool
	}{
		{name: "app", source: sessionwire.InputSourceAgent, text: "/skill example", state: sessionwire.InputStateAccepted},
		{name: "schedule", source: sessionwire.InputSourceSchedule, text: "/skill example", state: sessionwire.InputStateAccepted},
		{name: "subagent", source: sessionwire.InputSourceUser, text: "/skill example", state: sessionwire.InputStateAccepted, child: true},
		{name: "plain human", source: sessionwire.InputSourceUser, text: "ordinary text", state: sessionwire.InputStateAccepted},
		{name: "config", source: sessionwire.InputSourceUser, text: "/config change", state: sessionwire.InputStateAccepted},
		{name: "rejected skill", source: sessionwire.InputSourceUser, text: "/skill example", state: sessionwire.InputStateRejected},
		{name: "human skill", source: sessionwire.InputSourceUser, text: " /skill example", state: sessionwire.InputStateAccepted, allowed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			store, db, project, root := protocolDatabase(t)
			caller := root
			if test.child {
				caller = sessionstoretest.BareRoot(t, db, project, "m", "", nil)
				_, err := db.ExecContext(
					t.Context(),
					"UPDATE sessions SET parent_id = ?, root_id = ? WHERE id = ?",
					root,
					root,
					caller,
				)
				require.NoError(t, err)
			}

			queued, err := store.Enqueue(t.Context(), sessionstore.Input{
				SessionID:  caller,
				Source:     test.source,
				Content:    test.text,
				Attributes: map[string]any{sessionwire.InputAttributeSenderApp: "bot"},
			})
			require.NoError(t, err)
			server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			client := agentclient.New(socketTransport(t, server), openTestTree(t, server, root))
			result, err := client.Commit(t.Context(), sessionwire.Commit{
				SessionID: caller,
				Accept: []sessionwire.Accept{{
					InputID:   queued.Input.ID,
					State:     test.state,
					Reason:    "resolution",
					SkillName: "example",
					LinkRef:   -1,
				}},
			})
			if test.allowed {
				require.NoError(t, err)
				require.Len(t, result.Outputs, 1)
				assert.Equal(t, "🔧 Activated skill: example", result.Outputs[0].Content)
				return
			}

			require.Error(t, err)
			assert.Nil(t, result)
			pending, err := store.ListPending(t.Context(), caller)
			require.NoError(t, err)
			assert.Contains(t, pendingInputIDs(pending), queued.Input.ID)
			outputs, err := store.ChatOutputs(t.Context(), root, 0, 100)
			require.NoError(t, err)
			assert.Empty(t, outputs)
		})
	}
}
