package agentserver

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestProcessCallsStayInsideTheCallingSession(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		for _, sibling := range []bool{false, true} {
			for _, method := range []string{"update", "advertise", "finalize", "get"} {
				name := map[bool]string{false: "inprocess", true: "http"}[overHTTP]
				name += map[bool]string{false: "/other-tree/", true: "/same-tree/"}[sibling] + method
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					store, db, project, root := protocolDatabase(t)
					owner := sessionstoretest.BareRoot(t, db, project, "m", "", nil)
					ownerRoot := owner
					if sibling {
						var err error
						owner, err = store.CreateSubagentSession(t.Context(), project, root, root, "general", "m", "")
						require.NoError(t, err)
						ownerRoot = root
					}
					ledger := backgroundprocess.NewStore(db, store)
					now := time.Now().UTC()
					foreign := sessionwire.Process{
						ID:            "bgp_1_2",
						SessionID:     owner,
						RootSessionID: ownerRoot,
						ToolCallID:    "bash-call",
						OutputPath:    "foreign.output",
						CreatedAt:     now,
						Deadline:      now.Add(time.Minute),
						State:         sessionwire.ProcessStateRunning,
					}
					if method == "finalize" {
						foreign.AdvertisedAt = &now
					}
					require.NoError(t, ledger.InsertProcess(t.Context(), foreign))
					own := foreign
					own.ID, own.SessionID, own.RootSessionID = "bgp_1_3", root, root
					own.AdvertisedAt = &now
					require.NoError(t, ledger.InsertProcess(t.Context(), own))
					server := New(store, nil, ledger, nil, nil, nil, nil, nil, nil, nil, nil, nil)
					client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, root))
					err := callForeignProcess(t.Context(), client, root, foreign.ID, method)
					require.ErrorIs(t, err, sessionwire.ErrProcessNotFound)
					missingErr := callForeignProcess(t.Context(), client, root, "bgp_9_9", method)
					require.EqualError(t, err, missingErr.Error())
					after, err := ledger.GetProcess(t.Context(), foreign.ID)
					require.NoError(t, err)
					assert.Equal(t, foreign, after)
					var inputs int
					require.NoError(
						t,
						db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM session_inbox WHERE source = 'process'`).
							Scan(&inputs),
					)
					assert.Zero(t, inputs)
					listed, err := client.ListRunningProcesses(t.Context(), root)
					require.NoError(t, err)
					require.Len(t, listed, 1)
					assert.Equal(t, own, listed[0])
				})
			}
		}
	}
}

func TestRegisterProcess_ServerDecidesOwnerAndPath(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			t.Parallel()
			store, db, project, root := protocolDatabase(t)
			child, err := store.CreateSubagentSession(t.Context(), project, root, root, "general", "m", "")
			require.NoError(t, err)
			ledger := backgroundprocess.NewStore(db, store)
			server := New(store, nil, ledger, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			transport := protocolTransport(t, server, overHTTP)
			token := openTestTree(t, server, root)
			client := agentclient.New(transport, token)
			now := time.Now().UTC()
			forged := sessionwire.Process{
				ID:            "bgp_1_2",
				SessionID:     root + 100,
				RootSessionID: root + 200,
				OutputPath:    "/chosen/by/the/caller",
				State:         sessionwire.ProcessStateFailed,
				ToolCallID:    "bash-call",
				Command:       "private command",
				CreatedAt:     now,
				Deadline:      now.Add(time.Minute),
				AdvertisedAt:  &now,
				OutputSize:    99,
				HostIntent:    sessionwire.ProcessIntentAgentCancelled,
			}
			require.NoError(t, client.RegisterProcess(t.Context(), child, forged))
			got, err := ledger.GetProcess(t.Context(), forged.ID)
			require.NoError(t, err)
			name, err := coagenthome.ProcessOutputName(project, child, forged.ID)
			require.NoError(t, err)
			path, err := coagenthome.Join(coagenthome.ProcessesDirName, name)
			require.NoError(t, err)
			assert.Equal(t, sessionwire.Process{
				ID:            forged.ID,
				SessionID:     child,
				RootSessionID: root,
				ToolCallID:    forged.ToolCallID,
				OutputPath:    path,
				CreatedAt:     now,
				Deadline:      forged.Deadline,
				AdvertisedAt:  &now,
				State:         sessionwire.ProcessStateRunning,
			}, got)
			raw := agentv1connect.NewProcessServiceClient(bearerClient(transport, token))
			for _, id := range []string{"../../x", "bgp_1", "bgp_1_2/../x"} {
				_, err := raw.RegisterProcess(t.Context(), &agentv1.RegisterProcessRequest{
					SessionId: child,
					ProcessId: id,
					CreatedAt: timestamppb.New(now),
					Deadline:  timestamppb.New(forged.Deadline),
				})
				assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), id)
			}
			rows, err := ledger.ListRunning(t.Context())
			require.NoError(t, err)
			assert.Len(t, rows, 1)
		})
	}
}

func callForeignProcess(
	ctx context.Context,
	client *agentclient.Client,
	sessionID int64,
	processID, method string,
) error {
	switch method {
	case "update":
		return client.UpdateProcessOutput(ctx, sessionID, processID, 99)
	case "advertise":
		_, err := client.AdvertiseProcess(ctx, sessionID, processID)
		return err
	case "finalize":
		exitCode := 0
		_, err := client.FinalizeProcess(ctx, sessionID, processID, sessionwire.ProcessEnd{
			State: sessionwire.ProcessStateCompleted, ExitCode: &exitCode,
			Preview: sessionwire.OutputPreview{Status: sessionwire.PreviewText, Text: "foreign output"},
		})
		return err
	default:
		_, err := client.GetProcess(ctx, sessionID, processID)
		return err
	}
}
