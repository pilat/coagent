package agentserver

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/version"
)

type recoveredPreviews struct {
	previews map[string]sessionwire.OutputPreview
	err      error
}

func TestRecoverProcesses_GivesUpAfterItsDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, client, _, _ := inProcessControlFixture(t)
		started := time.Now()
		_, err := server.RecoverProcesses(t.Context(), 1, []sessionwire.Process{{ID: "unanswered"}})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, recoverTimeout, time.Since(started))
		commands := server.treeControl(1)
		assert.Empty(t, commands.requests)
		_, err = client.Answer(t.Context(), &agentv1.AnswerRequest{RequestId: commands.queue[1].GetRequestId()})
		require.NoError(t, err, "the caller gave up, not the agent")
		assert.Empty(t, commands.abandoned)
		_, err = client.Answer(t.Context(), &agentv1.AnswerRequest{RequestId: commands.queue[1].GetRequestId()})
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	})
}

func TestRecoverProcesses_AnUnattachedAgentKeepsItsRequestDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, _, token, _ := inProcessControlFixture(t)
		defer server.End(token, ErrAgentEnded)

		result := deadlineCall(func() error {
			_, err := server.RecoverProcesses(t.Context(), 1, []sessionwire.Process{{ID: "unanswered"}})
			return err
		})
		synctest.Wait()
		time.Sleep(recoverTimeout)
		synctest.Wait()

		select {
		case err := <-result:
			require.ErrorIs(t, err, context.DeadlineExceeded)
		default:
			t.Fatal("recovery waited past its request deadline before attachment")
		}

		assertNoOverdue(t, server.treeControl(1).overdue)
	})
}

func TestRecoverProcesses_AnAttachedAgentMarksItsRequestDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, _, token, _ := inProcessControlFixture(t)
		defer server.End(token, ErrAgentEnded)
		commands := server.treeControl(1)

		require.NoError(t, commands.attach())
		_, err := server.RecoverProcesses(t.Context(), 1, []sessionwire.Process{{ID: "unanswered"}})

		require.ErrorIs(t, err, ErrAgentEnded)
		require.ErrorIs(t, <-commands.overdue, errAnswerOverdue)
	})
}

func TestCancelProcesses_WithoutAnAgentReturnsAtOnce(t *testing.T) {
	server, _, token, ctx := controlFixture(t)
	server.End(token, ErrAgentEnded)
	require.NoError(t, server.CancelProcesses(ctx, 1, []int64{1, 2}, sessionwire.ProcessIntentSessionStopped))
}

func TestRecoverProcesses_WithoutAnAgentFails(t *testing.T) {
	server, _, token, ctx := controlFixture(t)
	server.End(token, ErrAgentEnded)
	previews, err := server.RecoverProcesses(ctx, 1, []sessionwire.Process{{ID: "unconfirmed"}})
	require.ErrorIs(t, err, ErrAgentEnded)
	assert.Nil(t, previews)
}

func TestRecoverProcesses_BindsTheAnswerToItsAgentAndRows(t *testing.T) {
	server, own, _, ctx := controlFixture(t)
	otherToken := openTestTree(t, server, 2)
	t.Cleanup(func() { server.End(otherToken, ErrAgentEnded) })
	other := agentv1connect.NewAgentServiceClient(bearerClient(socketTransport(t, server), otherToken))
	stream, err := own.Attach(ctx, &agentv1.AttachRequest{BuildVersion: version.Version})
	require.NoError(t, err)
	defer stream.Close()
	receiveTestTree(t, stream)
	results := make(chan recoveredPreviews, 1)
	row := sessionwire.Process{
		ID:            "requested",
		SessionID:     1,
		RootSessionID: 1,
		OutputPath:    "requested.output",
	}
	go func() {
		previews, recoverErr := server.RecoverProcesses(ctx, 1, []sessionwire.Process{row})
		results <- recoveredPreviews{previews: previews, err: recoverErr}
	}()
	message, err := stream.Receive()
	require.NoError(t, err)
	processes := message.GetRecoverProcesses().GetProcesses()
	require.Len(t, processes, 1)
	assert.Equal(t, row.ID, processes[0].GetId())
	assert.Equal(t, row.OutputPath, processes[0].GetOutputPath())
	request := &agentv1.AnswerRequest{
		RequestId: message.GetRequestId(),
		Previews: []*agentv1.ProcessPreview{
			{ProcessId: row.ID, Text: "requested output", Status: sessionwire.PreviewText},
			{ProcessId: "foreign", Text: "foreign output", Status: sessionwire.PreviewText},
		},
	}
	_, err = other.Answer(ctx, request)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	select {
	case <-results:
		t.Fatal("another tree answered recovery")
	default:
	}
	_, err = own.Answer(ctx, request)
	require.NoError(t, err)
	select {
	case result := <-results:
		require.NoError(t, result.err)
		assert.Equal(t, map[string]sessionwire.OutputPreview{
			row.ID: {Text: "requested output", Status: sessionwire.PreviewText},
		}, result.previews)
	case <-ctx.Done():
		t.Fatal("recovery did not receive its agent's answer")
	}
	_, err = own.Answer(ctx, request)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
}

func TestCancelProcesses_WaitsForTheNamedSessionsAnswer(t *testing.T) {
	server, client, _, ctx := controlFixture(t)
	stream, err := client.Attach(ctx, &agentv1.AttachRequest{BuildVersion: version.Version})
	require.NoError(t, err)
	defer stream.Close()
	receiveTestTree(t, stream)
	result := make(chan error, 1)
	go func() {
		result <- server.CancelProcesses(ctx, 1, []int64{3, 5}, sessionwire.ProcessIntentSessionKilled)
	}()
	message, err := stream.Receive()
	require.NoError(t, err)
	assert.Equal(t, []int64{3, 5}, message.GetCancelProcesses().GetSessionIds())
	assert.Equal(t, string(sessionwire.ProcessIntentSessionKilled), message.GetCancelProcesses().GetHostIntent())
	select {
	case cancelErr := <-result:
		t.Fatalf("cancel returned before the agent joined its processes: %v", cancelErr)
	default:
	}
	_, err = client.Answer(ctx, &agentv1.AnswerRequest{RequestId: message.GetRequestId()})
	require.NoError(t, err)
	select {
	case cancelErr := <-result:
		require.NoError(t, cancelErr)
	case <-ctx.Done():
		t.Fatal("cancel did not receive its agent's answer")
	}
}
