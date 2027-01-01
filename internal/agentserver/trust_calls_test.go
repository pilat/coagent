package agentserver

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestEveryCallRefusesASessionOutsideItsTree(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	store := &protocolStore{sessions: map[int64]*sessionwire.SessionRecord{
		2: {ID: 2, RootID: 1, ProjectID: 1}, 9: {ID: 9, RootID: 9},
	}}
	events := 0
	processes := &protocolProcesses{process: sessionwire.Process{
		ID:            "bgp_1_2",
		SessionID:     2,
		RootSessionID: 1,
		State:         sessionwire.ProcessStateRunning,
	}}
	owner := &protocolToolOwner{}
	ledgers := &protocolLedgers{}
	configuration := &protocolConfiguration{}
	server := New(
		store,
		eventFunc(func(int64, sessionevent.Notification) { events++ }),
		processes,
		owner,
		owner,
		ledgers,
		ledgers,
		ledgers,
		ledgers,
		configuration,
		configuration,
		NewSources(sourcesPayloadMarketplaces{}, ledgers, testExpandReferences),
	)
	client := bearerClient(socketTransport(t, server), openTestTree(t, server, 1))
	count := 0
	for spec := range server.server.Specs() {
		method, ok := spec.Schema.(protoreflect.MethodDescriptor)
		require.True(t, ok)
		sessionField := method.Input().Fields().ByName("session_id")
		if sessionField == nil {
			require.Contains(t, []string{
				agentv1connect.AgentServiceAttachProcedure,
				agentv1connect.AgentServiceAnswerProcedure,
			}, spec.Procedure)
			continue
		}
		count++
		request := dynamicpb.NewMessage(method.Input())
		response := dynamicpb.NewMessage(method.Output())
		request.Set(sessionField, protoreflect.ValueOfInt64(9))
		store.clearCalls()
		owner.reset()
		ledgers.reset()
		configuration.calls = 0
		before := events
		err := callProtocolMethod(t.Context(), client, spec, request, response)
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), spec.Procedure)
		calls, _ := store.recordedCalls()
		if spec.Procedure == agentv1connect.AgentServiceReportRunEndProcedure {
			assert.Empty(t, calls, spec.Procedure)
			require.ErrorContains(t, err, "session 9 has no activated run", spec.Procedure)
		} else {
			assert.Equal(t, []string{"GetSession"}, calls, spec.Procedure)
		}
		assert.Equal(t, before, events)
		assert.Empty(t, owner.recorded(), spec.Procedure)
		assert.Empty(t, ledgers.recorded(), spec.Procedure)
		assert.Zero(t, configuration.calls, spec.Procedure)
		server.OpenRun(2, ModelChoice{Client: &protocolModel{}})
		server.Activate(1, sessionwire.Opening{Record: store.sessions[2]}, true, true)
		request.Set(sessionField, protoreflect.ValueOfInt64(2))
		for i := range method.Input().Fields().Len() {
			field := method.Input().Fields().Get(i)
			if field.Kind() == protoreflect.BytesKind && !field.IsList() {
				request.Set(field, protoreflect.ValueOfBytes([]byte(`{}`)))
			}
			if field.Name() == "document" && field.Kind() == protoreflect.StringKind {
				request.Set(field, protoreflect.ValueOfString("complete document"))
			}
			if field.Name() == "query" {
				request.Set(field, protoreflect.ValueOfString("query"))
			}
			if field.Name() == "tool_call_id" {
				request.Set(field, protoreflect.ValueOfString("tool-call"))
			}
			if field.Name() == "process_id" {
				id := "bgp_1_2"
				if method.Name() == "RegisterProcess" {
					id = "bgp_1_3"
				}
				request.Set(field, protoreflect.ValueOfString(id))
			}
			if field.Name() == "created_at" || field.Name() == "deadline" {
				request.Set(field, protoreflect.ValueOfMessage(timestamppb.New(time.Now()).ProtoReflect()))
			}
			if method.Name() == "FinalizeProcess" && field.Name() == "state" {
				request.Set(field, protoreflect.ValueOfString(string(sessionwire.ProcessStateCompleted)))
			}
		}
		if method.Name() == "Emit" {
			request.Set(
				method.Input().Fields().ByName("notification"),
				protoreflect.ValueOfBytes([]byte(`{"type":"heartbeat"}`)),
			)
		}

		setLedgerRequestKind(request, method)
		server.openGrant(2, 1, grantedCalls[spec.Procedure])
		store.clearCalls()
		err = callProtocolMethod(t.Context(), client, spec, request, response)
		require.NoError(t, err, spec.Procedure)
		if method.Name() == "GetChildSessionStats" || method.Name() == "GetSessionTreeUsage" {
			_, root := store.recordedCalls()
			assert.Equal(t, int64(1), root, spec.Procedure)
		}
	}

	assert.Equal(t, 58, count)
	assert.Equal(t, 1, events)
}

func callProtocolMethod(ctx context.Context, client *connect.Client, spec connect.Spec, request, response any) error {
	if spec.StreamType != connect.StreamTypeClient {
		return client.CallUnary(ctx, spec, request, response)
	}

	stream, err := client.CallClientStream(ctx, spec)
	if err != nil {
		return err
	}

	defer stream.Close()

	if err := stream.Send(request); err != nil {
		return stream.Receive(response)
	}

	if err := stream.CloseSend(); err != nil {
		return err
	}

	return stream.Receive(response)
}
