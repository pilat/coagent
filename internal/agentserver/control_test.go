package agentserver

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/version"
)

func TestAttach_RefusesAnotherBuild(t *testing.T) {
	server, client, _, ctx := controlFixture(t)
	stream, err := client.Attach(ctx, &agentv1.AttachRequest{BuildVersion: version.Version + "-different"})
	require.NoError(t, err)
	defer stream.Close()
	_, err = stream.Receive()
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	assert.False(t, server.treeControl(1).attached)
}

func TestAttach_OneAgentPerToken(t *testing.T) {
	server, client, _, ctx := controlFixture(t)
	first := attachControl(ctx, t, server, client)
	defer first.Close()
	second, err := client.Attach(ctx, &agentv1.AttachRequest{BuildVersion: version.Version})
	require.NoError(t, err)
	defer second.Close()
	_, err = second.Receive()
	assert.Equal(t, connect.CodeAlreadyExists, connect.CodeOf(err))
}

func TestAttach_DeliversQueuedMessagesInOrder(t *testing.T) {
	server, client, _, ctx := controlFixture(t)
	control := server.treeControl(1)
	for _, id := range []int64{3, 5, 7} {
		control.send(&agentv1.AttachResponse{Message: &agentv1.AttachResponse_Stop{Stop: &agentv1.Stop{SessionId: id}}})
	}
	stream, err := client.Attach(ctx, &agentv1.AttachRequest{BuildVersion: version.Version})
	require.NoError(t, err)
	defer stream.Close()
	for index, id := range []int64{3, 5, 7} {
		message, err := stream.Receive()
		require.NoError(t, err)
		assert.EqualValues(t, index+1, message.GetSequence())
		assert.Equal(t, id, message.GetStop().GetSessionId())
		assert.Zero(t, message.GetRequestId())
	}
}

func TestAnswer_RefusesARequestOfAnotherTree(t *testing.T) {
	server, own, _, ctx := controlFixture(t)
	otherToken := server.Open(2)
	other := agentv1connect.NewAgentServiceClient(bearerClient(server.Transport(), otherToken))
	control := server.treeControl(1)
	answer := control.request(&agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_RetireSession{RetireSession: &agentv1.RetireSession{SessionId: 1}},
	})
	stream, err := own.Attach(ctx, &agentv1.AttachRequest{BuildVersion: version.Version})
	require.NoError(t, err)
	defer stream.Close()
	message, err := stream.Receive()
	require.NoError(t, err)
	_, err = other.Answer(ctx, &agentv1.AnswerRequest{RequestId: message.GetRequestId()})
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	select {
	case err := <-answer:
		t.Fatalf("another tree resolved the request: %v", err)
	default:
	}
	_, err = own.Answer(ctx, &agentv1.AnswerRequest{RequestId: message.GetRequestId()})
	require.NoError(t, err)
	require.NoError(t, <-answer)
}

func TestAnswer_RefusesASecondAnswer(t *testing.T) {
	server, client, _, ctx := controlFixture(t)
	message := &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_SetModel{SetModel: &agentv1.SetModel{SessionId: 1}},
	}
	answer := server.treeControl(1).request(message)
	_, err := client.Answer(ctx, &agentv1.AnswerRequest{RequestId: message.GetRequestId(), Error: "refused"})
	require.NoError(t, err)
	require.EqualError(t, <-answer, "refused")
	_, err = client.Answer(ctx, &agentv1.AnswerRequest{RequestId: message.GetRequestId()})
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	select {
	case err := <-answer:
		t.Fatalf("one request yielded a second answer: %v", err)
	default:
	}
}

func TestEnd_KeepsTheSuccessorsToken(t *testing.T) {
	server, _, previous, ctx := controlFixture(t)
	next := server.Open(1)
	server.End(previous)
	client := agentv1connect.NewSessionServiceClient(bearerClient(server.Transport(), next))
	_, err := client.ListPending(ctx, &agentv1.ListPendingRequest{SessionId: 1})
	require.NoError(t, err)
	_, exists := server.tokens[sha256.Sum256([]byte(next))]
	assert.True(t, exists)
}

func TestEnd_FailsOpenRequests(t *testing.T) {
	server, _, token, _ := controlFixture(t)
	control := server.treeControl(1)
	first := server.RetireSession(1, 1)
	second := server.RetireSession(1, 2)
	server.End(token)
	require.ErrorIs(t, <-first, errAgentEnded)
	require.ErrorIs(t, <-second, errAgentEnded)
	require.ErrorIs(t, <-control.request(&agentv1.AttachResponse{}), errAgentEnded)
	assert.Empty(t, control.requests)
}

func TestSwitchModel_WithoutARunTellsNobody(t *testing.T) {
	server, _, _, _ := controlFixture(t)
	model := &protocolModel{}
	assert.Nil(t, server.SwitchModel(1, ModelChoice{Model: "new", Client: model}))
	assert.Equal(t, 1, model.closed)
	assert.Empty(t, server.treeControl(1).queue)
}

func controlFixture(t *testing.T) (*Server, agentv1connect.AgentServiceClient, string, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	server := New(
		&protocolStore{},
		eventFunc(func(int64, sessionevent.Notification) {}),
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)
	token := server.Open(1)
	t.Cleanup(func() { server.End(token) })
	client := agentv1connect.NewAgentServiceClient(bearerClient(server.Transport(), token))
	return server, client, token, ctx
}

func attachControl(
	ctx context.Context,
	t *testing.T,
	server *Server,
	client agentv1connect.AgentServiceClient,
) agentv1connect.AgentServiceAttachClientStream {
	t.Helper()
	server.treeControl(1).
		send(&agentv1.AttachResponse{Message: &agentv1.AttachResponse_Stop{Stop: &agentv1.Stop{SessionId: 1}}})
	stream, err := client.Attach(ctx, &agentv1.AttachRequest{BuildVersion: version.Version})
	require.NoError(t, err)
	_, err = stream.Receive()
	require.NoError(t, err)
	return stream
}
