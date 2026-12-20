package agentserver

import (
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestFinalizeProcess_RefusesNonterminalStatesWithoutWrites(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		for _, state := range []string{string(sessionwire.ProcessStateRunning), "", "unknown"} {
			name := map[bool]string{false: "inprocess/", true: "http/"}[overHTTP] + state
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				store, db, _, root := protocolDatabase(t)
				ledger := backgroundprocess.NewStore(db, store)
				now := time.Now().UTC()
				before := sessionwire.Process{
					ID:            "bgp_42_1",
					SessionID:     root,
					RootSessionID: root,
					ToolCallID:    "bash-call",
					OutputPath:    "process.output",
					CreatedAt:     now,
					Deadline:      now.Add(time.Minute),
					AdvertisedAt:  &now,
					State:         sessionwire.ProcessStateRunning,
				}
				require.NoError(t, ledger.InsertProcess(t.Context(), before))
				server := New(store, nil, ledger, nil, nil, nil, nil, nil, nil, nil, nil, nil)
				transport := protocolTransport(t, server, overHTTP)
				client := agentv1connect.NewProcessServiceClient(bearerClient(transport, openTestTree(t, server, root)))
				_, err := client.FinalizeProcess(t.Context(), &agentv1.FinalizeProcessRequest{
					SessionId:     root,
					ProcessId:     before.ID,
					State:         state,
					OutputSize:    999,
					Preview:       "must not be delivered",
					PreviewStatus: sessionwire.PreviewText,
				})
				assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
				after, err := ledger.GetProcess(t.Context(), before.ID)
				require.NoError(t, err)
				assert.Equal(t, before, after)
				var inputs int
				require.NoError(t, db.QueryRowContext(t.Context(),
					`SELECT COUNT(*) FROM session_inbox WHERE source = 'process'`).Scan(&inputs))
				assert.Zero(t, inputs)
			})
		}
	}
}
