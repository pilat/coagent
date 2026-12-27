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

func TestAttach_RequiresItsRootIdentity(t *testing.T) {
	commands := newControl()
	ctx := context.WithValue(t.Context(), controlKey{}, commands)
	server := &Server{}

	var stream agentv1connect.AgentServiceAttachServerStream

	err := server.Attach(ctx, &agentv1.AttachRequest{BuildVersion: version.Version}, stream)

	require.ErrorContains(t, err, "root identity is missing")
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
	assert.False(t, commands.attached)
}

func TestAttach_OneAgentPerToken(t *testing.T) {
	_, client, _, ctx := controlFixture(t)
	first := attachControl(ctx, t, client)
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
		require.NoError(t, control.send(&agentv1.AttachResponse{
			Message: &agentv1.AttachResponse_Stop{Stop: &agentv1.Stop{SessionId: id}},
		}))
	}
	stream, err := client.Attach(ctx, &agentv1.AttachRequest{BuildVersion: version.Version})
	require.NoError(t, err)
	defer stream.Close()
	receiveTestTree(t, stream)
	for index, id := range []int64{3, 5, 7} {
		message, err := stream.Receive()
		require.NoError(t, err)
		assert.EqualValues(t, index+2, message.GetSequence())
		assert.Equal(t, id, message.GetStop().GetSessionId())
		assert.Zero(t, message.GetRequestId())
	}
}

func TestAnswer_RefusesARequestOfAnotherTree(t *testing.T) {
	server, own, token, ctx := controlFixture(t)
	server.Launched(token)
	otherToken := openTestTree(t, server, 2)
	other := agentv1connect.NewAgentServiceClient(bearerClient(socketTransport(t, server), otherToken))
	control := server.treeControl(1)
	answer := control.requestWithin(stopTimeout, ErrStopOverdue, &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_RetireSession{RetireSession: &agentv1.RetireSession{SessionId: 1}},
	})
	stream, err := own.Attach(ctx, &agentv1.AttachRequest{BuildVersion: version.Version})
	require.NoError(t, err)
	defer stream.Close()
	receiveTestTree(t, stream)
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
	answer := server.treeControl(1).requestWithin(modelTimeout, errAnswerOverdue, message)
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

func TestAnswer_ForgettingAnAnsweredRequestRemembersNothing(t *testing.T) {
	server, client, _, ctx := controlFixture(t)
	commands := server.treeControl(1)
	message := &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_GetBranch{GetBranch: &agentv1.GetBranch{}},
	}
	commands.requestAnswer(message)
	_, err := client.Answer(ctx, &agentv1.AnswerRequest{RequestId: message.GetRequestId()})
	require.NoError(t, err)
	commands.forget(message.GetRequestId())
	assert.Empty(t, commands.abandoned)
	_, err = client.Answer(ctx, &agentv1.AnswerRequest{RequestId: message.GetRequestId()})
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
}

func TestEnd_ForgetsTheAnswersNobodyOwes(t *testing.T) {
	server, _, token, ctx := controlFixture(t)
	commands := server.treeControl(1)
	readCtx, cancel := context.WithCancel(ctx)
	cancel()
	_, err := server.ListSkills(readCtx, 1)
	require.ErrorIs(t, err, ErrNoAnswer)
	require.Len(t, commands.abandoned, 1)

	cause := NewStartError(assert.AnError)
	server.End(token, cause)
	retained := server.treeControl(1)
	require.Same(t, commands, retained)
	assert.Empty(t, retained.abandoned)
	_, err = server.ListSkills(ctx, 1)
	require.ErrorIs(t, err, cause)
}

func TestEnd_KeepsTheSuccessorsToken(t *testing.T) {
	server, _, previous, ctx := controlFixture(t)
	next := openTestTree(t, server, 1)
	server.End(previous, ErrAgentEnded)
	client := agentv1connect.NewSessionServiceClient(bearerClient(socketTransport(t, server), next))
	_, err := client.ListPending(ctx, &agentv1.ListPendingRequest{SessionId: 1})
	require.NoError(t, err)
	_, exists := server.tokens[sha256.Sum256([]byte(next))]
	assert.True(t, exists)
}

func TestEnd_FailsOpenRequests(t *testing.T) {
	server, _, token, _ := controlFixture(t)
	control := server.treeControl(1)
	first := control.requestAnswer(&agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_GetBranch{GetBranch: &agentv1.GetBranch{}},
	}).done
	server.End(token, ErrAgentEnded)
	require.ErrorIs(t, <-first, ErrAgentEnded)
	require.ErrorIs(t, <-control.requestAnswer(&agentv1.AttachResponse{}).done, ErrAgentEnded)
	assert.Empty(t, control.requests)
}

func TestSwitchModel_WithoutARunTellsNobody(t *testing.T) {
	server, client, _, ctx := controlFixture(t)
	stream := attachControl(ctx, t, client)
	defer stream.Close()
	model := &protocolModel{}
	assert.Nil(t, server.SwitchModel(1, ModelChoice{Model: "new", Client: model}))
	assert.Equal(t, 1, model.closed)
	assert.Empty(t, server.treeControl(1).queue)
}

func controlFixture(t *testing.T) (*Server, agentv1connect.AgentServiceClient, string, context.Context) {
	t.Helper()
	return controlFixtureUsing(t, false)
}

func inProcessControlFixture(t *testing.T) (*Server, agentv1connect.AgentServiceClient, string, context.Context) {
	t.Helper()
	return controlFixtureUsing(t, true)
}

func controlFixtureUsing(
	t *testing.T,
	inProcess bool,
) (*Server, agentv1connect.AgentServiceClient, string, context.Context) {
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
	token := openTestTree(t, server, 1)
	t.Cleanup(func() { server.End(token, ErrAgentEnded) })
	var transport connect.Transport
	if inProcess {
		transport = inProcessTransport(server)
	} else {
		transport = socketTransport(t, server)
	}
	client := agentv1connect.NewAgentServiceClient(bearerClient(transport, token))
	return server, client, token, ctx
}

func attachControl(
	ctx context.Context,
	t *testing.T,
	client agentv1connect.AgentServiceClient,
) agentv1connect.AgentServiceAttachClientStream {
	t.Helper()
	stream, err := client.Attach(ctx, &agentv1.AttachRequest{BuildVersion: version.Version})
	require.NoError(t, err)
	receiveTestTree(t, stream)
	return stream
}
