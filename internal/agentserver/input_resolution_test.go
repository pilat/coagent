package agentserver

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func assertInputResolutionAuthority(t *testing.T) {
	t.Helper()
	store, _, _, root := protocolDatabase(t)
	server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	client := agentclient.New(socketTransport(t, server), openTestTree(t, server, root))
	for _, test := range []struct {
		source    sessionwire.InputSource
		text      string
		handled   bool
		rejected  bool
		cancelled bool
	}{
		{source: sessionwire.InputSourceUser, text: "ordinary text"},
		{source: sessionwire.InputSourceUser, text: " /help ", handled: true, rejected: true},
		{source: sessionwire.InputSourceUser, text: "/status", handled: true, rejected: true},
		{source: sessionwire.InputSourceUser, text: "/schedules", handled: true, rejected: true},
		{source: sessionwire.InputSourceUser, text: "/compact now", handled: true, rejected: true},
		{source: sessionwire.InputSourceUser, text: "/config change", rejected: true},
		{source: sessionwire.InputSourceUser, text: "/budget change", rejected: true},
		{source: sessionwire.InputSourceUser, text: "/skill nosuch", rejected: true},
		{source: sessionwire.InputSourceUser, text: "/unknown", rejected: true},
		{source: sessionwire.InputSourceSchedule, text: "ordinary text"},
		{source: sessionwire.InputSourceSchedule, text: "/help", handled: true},
		{source: sessionwire.InputSourceSchedule, text: " /status ", handled: true},
		{source: sessionwire.InputSourceSchedule, text: "/schedules", handled: true},
		{source: sessionwire.InputSourceSchedule, text: "/compact now", handled: true},
		{source: sessionwire.InputSourceSchedule, text: "/config change"},
		{source: sessionwire.InputSourceSchedule, text: "/budget change"},
		{source: sessionwire.InputSourceSchedule, text: "/skill nosuch"},
		{source: sessionwire.InputSourceSchedule, text: "/unknown"},
		{source: sessionwire.InputSourceAgent, text: "/help"},
		{source: sessionwire.InputSourceSubagent, text: "/status"},
		{source: sessionwire.InputSourceProcess, text: "/compact"},
		{source: sessionwire.InputSourceCallResult, text: "result", handled: true, rejected: true, cancelled: true},
	} {
		for _, state := range []sessionwire.InputState{sessionwire.InputStateAccepted, sessionwire.InputStateHandled, sessionwire.InputStateRejected, sessionwire.InputStateCancelled} {
			t.Run(fmt.Sprintf("%s/%s/%s", test.source, test.text, state), func(t *testing.T) {
				queued, err := store.Enqueue(t.Context(), sessionstore.Input{
					SessionID:  root,
					Source:     test.source,
					Content:    test.text,
					Attributes: map[string]any{"call_id": "test-call-" + string(state), "tool_id": "sleep"},
				})
				require.NoError(t, err)
				result, err := client.Commit(t.Context(), sessionwire.Commit{
					SessionID: root,
					Accept: []sessionwire.Accept{{
						InputID: queued.Input.ID,
						State:   state,
						Reason:  "resolution",
						LinkRef: -1,
					}},
				})
				allowed := state == sessionwire.InputStateAccepted ||
					(state == sessionwire.InputStateHandled && test.handled) ||
					(state == sessionwire.InputStateRejected && test.rejected) ||
					(state == sessionwire.InputStateCancelled && test.cancelled)
				if allowed {
					require.NoError(t, err)
					require.NotNil(t, result)
					return
				}

				require.Error(t, err)
				assert.Nil(t, result)
				pending, err := store.ListPending(t.Context(), root)
				require.NoError(t, err)
				assert.Contains(t, pendingInputIDs(pending), queued.Input.ID)
			})
		}
	}
}
