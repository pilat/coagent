package agentserver

import (
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestEveryCallRefusesASessionOutsideItsTree(t *testing.T) {
	t.Parallel()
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
	)
	server.OpenModel(2, ModelChoice{Client: &protocolModel{}})
	client := bearerClient(server.Transport(), server.Open(1))
	count := 0
	for spec := range server.server.Specs() {
		count++
		method, ok := spec.Schema.(protoreflect.MethodDescriptor)
		require.True(t, ok)
		request := dynamicpb.NewMessage(method.Input())
		response := dynamicpb.NewMessage(method.Output())
		request.Set(method.Input().Fields().ByName("session_id"), protoreflect.ValueOfInt64(9))
		store.clearCalls()
		owner.reset()
		ledgers.reset()
		configuration.calls = 0
		before := events
		err := client.CallUnary(t.Context(), spec, request, response)
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), spec.Procedure)
		calls, _ := store.recordedCalls()
		assert.Equal(t, []string{"GetSession"}, calls, spec.Procedure)
		assert.Equal(t, before, events)
		assert.Empty(t, owner.recorded(), spec.Procedure)
		assert.Empty(t, ledgers.recorded(), spec.Procedure)
		assert.Zero(t, configuration.calls, spec.Procedure)
		request.Set(method.Input().Fields().ByName("session_id"), protoreflect.ValueOfInt64(2))
		for i := range method.Input().Fields().Len() {
			field := method.Input().Fields().Get(i)
			if field.Kind() == protoreflect.BytesKind && !field.IsList() {
				request.Set(field, protoreflect.ValueOfBytes([]byte(`{}`)))
			}
			if field.Name() == "document" {
				request.Set(field, protoreflect.ValueOfString("complete document"))
			}
			if field.Name() == "query" {
				request.Set(field, protoreflect.ValueOfString("query"))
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
		store.clearCalls()
		err = client.CallUnary(t.Context(), spec, request, response)
		require.NoError(t, err, spec.Procedure)
		if method.Name() == "GetChildSessionStats" || method.Name() == "GetSessionTreeUsage" {
			_, root := store.recordedCalls()
			assert.Equal(t, int64(1), root, spec.Procedure)
		}
	}

	assert.Equal(t, 45, count)
	assert.Equal(t, 1, events)
}
