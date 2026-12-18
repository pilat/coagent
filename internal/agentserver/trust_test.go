package agentserver

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

func TestCommit_ServerDecidesSessionRootAndMode(t *testing.T) {
	t.Parallel()
	store, _, project, root := protocolDatabase(t)
	child, err := store.CreateSubagentSession(t.Context(), project, root, root, "general", "m", "")
	require.NoError(t, err)
	server := New(store, nil)
	client := agentv1connect.NewSessionServiceClient(bearerClient(server.Transport(), server.Open(root)))
	commit := sessionwire.Commit{
		SessionID: root + 100, RootID: root + 200, Mode: sessionwire.CommitLifecycle,
		Messages: []*transcript.Message{{Role: "assistant", Content: "the caller's answer"}},
	}
	data, err := json.Marshal(commit)
	require.NoError(t, err)
	_, err = client.Commit(t.Context(), &agentv1.CommitRequest{SessionId: child, Commit: data})
	require.NoError(t, err)
	messages, err := store.LoadActiveMessages(t.Context(), child)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	assert.Equal(t, child, messages[0].SessionID)
	assert.Equal(t, "the caller's answer", messages[0].Content)
	messages, err = store.LoadActiveMessages(t.Context(), root)
	require.NoError(t, err)
	assert.Empty(t, messages)
	require.NoError(t, store.UpdateSessionStatus(t.Context(), child, sessionwire.SessionStatusStopping))
	_, err = client.Commit(t.Context(), &agentv1.CommitRequest{SessionId: child, Commit: data})
	require.ErrorContains(t, err, sessionstore.ErrSessionStopping.Error())
	messages, err = store.LoadActiveMessages(t.Context(), child)
	require.NoError(t, err)
	assert.Len(t, messages, 1)

	recorder := &protocolStore{sessions: map[int64]*sessionwire.SessionRecord{child: {ID: child, RootID: root}}}
	server = New(recorder, nil)
	client = agentv1connect.NewSessionServiceClient(bearerClient(server.Transport(), server.Open(root)))
	_, err = client.Commit(t.Context(), &agentv1.CommitRequest{SessionId: child, Commit: data})
	require.NoError(t, err)
	assert.Equal(t, child, recorder.recordedCommit().SessionID)
	assert.Equal(t, root, recorder.recordedCommit().RootID)
	assert.Equal(t, sessionwire.CommitLoop, recorder.recordedCommit().Mode)
}

func TestCommit_RefusesAnOutputOfAnotherSession(t *testing.T) {
	for _, unfired := range []bool{false, true} {
		t.Run(map[bool]string{false: "outputs", true: "unfired"}[unfired], func(t *testing.T) {
			t.Parallel()
			store, _, _, root := protocolDatabase(t)
			server := New(store, nil)
			client := agentclient.New(server.Transport(), server.Open(root))
			commit := sessionwire.Commit{
				SessionID: root,
				Messages:  []*transcript.Message{{Role: "assistant", Content: "must not land"}},
			}
			outputs := []sessionwire.Output{
				{Session: root + 100, Type: sessionwire.OutputMessage, Content: "foreign output"},
			}
			if unfired {
				commit.Unfired.Outputs = outputs
			} else {
				commit.Outputs = outputs
			}

			_, err := client.Commit(t.Context(), commit)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "output session")
			raw := agentv1connect.NewSessionServiceClient(bearerClient(server.Transport(), server.Open(root)))
			payload, err := json.Marshal(commit)
			require.NoError(t, err)
			_, err = raw.Commit(t.Context(), &agentv1.CommitRequest{SessionId: root, Commit: payload})
			assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
			messages, err := store.LoadActiveMessages(t.Context(), root)
			require.NoError(t, err)
			assert.Empty(t, messages)
		})
	}
}

func TestEveryCallRefusesASessionOutsideItsTree(t *testing.T) {
	t.Parallel()
	store := &protocolStore{sessions: map[int64]*sessionwire.SessionRecord{
		2: {ID: 2, RootID: 1}, 9: {ID: 9, RootID: 9},
	}}
	events := 0
	server := New(store, eventFunc(func(int64, sessionevent.Notification) { events++ }))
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
		err := client.CallUnary(t.Context(), spec, request, response)
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), spec.Procedure)
		calls, _ := store.recordedCalls()
		assert.Equal(t, []string{"GetSession"}, calls, spec.Procedure)
		assert.Zero(t, events)
		request.Set(method.Input().Fields().ByName("session_id"), protoreflect.ValueOfInt64(2))
		for i := range method.Input().Fields().Len() {
			field := method.Input().Fields().Get(i)
			if field.Kind() == protoreflect.BytesKind {
				request.Set(field, protoreflect.ValueOfBytes([]byte(`{}`)))
			}
		}

		store.clearCalls()
		err = client.CallUnary(t.Context(), spec, request, response)
		require.NoError(t, err, spec.Procedure)
		if method.Name() == "GetChildSessionStats" || method.Name() == "GetSessionTreeUsage" {
			_, root := store.recordedCalls()
			assert.Equal(t, int64(1), root, spec.Procedure)
		}
	}

	assert.Equal(t, 11, count)
	assert.Equal(t, 1, events)
}

func TestCallsNeedALiveToken(t *testing.T) {
	t.Parallel()
	server := New(&protocolStore{}, nil)
	token := server.Open(1)
	raw, err := hex.DecodeString(token)
	require.NoError(t, err)
	assert.Len(t, raw, 32)
	assert.Equal(t, map[[32]byte]int64{sha256.Sum256([]byte(token)): 1}, server.tokens)
	for _, bad := range []string{"", "wrong-token"} {
		client := agentv1connect.NewSessionServiceClient(bearerClient(server.Transport(), bad))
		_, err := client.ListPending(t.Context(), &agentv1.ListPendingRequest{SessionId: 1})
		assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
	}

	client := agentv1connect.NewSessionServiceClient(bearerClient(server.Transport(), token))
	_, err = client.ListPending(t.Context(), &agentv1.ListPendingRequest{SessionId: 1})
	require.NoError(t, err)
	server.End(42)
	server.End(1)
	assert.Empty(t, server.tokens)
	_, err = client.ListPending(t.Context(), &agentv1.ListPendingRequest{SessionId: 1})
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
	next := server.Open(1)
	assert.NotEqual(t, token, next)
	client = agentv1connect.NewSessionServiceClient(bearerClient(server.Transport(), next))
	_, err = client.ListPending(t.Context(), &agentv1.ListPendingRequest{SessionId: 1})
	require.NoError(t, err)
}
