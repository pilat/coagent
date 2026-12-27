package agentserver

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/version"
)

func TestRun_WaitStopsARunAndStillWaitsForItsReport(t *testing.T) {
	server, client, _, ctx := controlFixture(t)
	server.OpenRun(1, grantModelChoice("m"))
	run := server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, false)
	stream, err := client.Attach(ctx, &agentv1.AttachRequest{BuildVersion: version.Version})
	require.NoError(t, err)
	defer stream.Close()
	receiveTestTree(t, stream)
	activation, err := stream.Receive()
	require.NoError(t, err)
	assert.Equal(t, int64(1), activation.GetActivate().GetSessionId())
	assert.True(t, activation.GetActivate().GetInputPending())
	assert.False(t, activation.GetActivate().GetActivationSettled())
	waitCtx, cancel := context.WithCancel(ctx)
	ended := make(chan sessionwire.RunEnd, 1)
	go func() {
		report, waitErr := run.Wait(waitCtx)
		assert.NoError(t, waitErr)
		ended <- report
	}()
	cancel()
	stop, err := stream.Receive()
	require.NoError(t, err)
	assert.Equal(t, int64(1), stop.GetStop().GetSessionId())
	select {
	case <-ended:
		t.Fatal("cancellation released Wait before the run's end report")
	default:
	}
	_, err = client.ReportRunEnd(ctx, &agentv1.ReportRunEndRequest{SessionId: 1, Suspended: true})
	require.NoError(t, err)
	select {
	case report := <-ended:
		assert.True(t, report.Suspended)
	case <-ctx.Done():
		t.Fatal("Wait did not receive the run's end report")
	}
}

func TestRunReports_NeedAnActivatedRunOfTheTree(t *testing.T) {
	for _, state := range []string{"absent", "not activated", "another tree"} {
		t.Run(state, func(t *testing.T) {
			server, client, token, ctx := controlFixture(t)
			sessionID := int64(1)
			if state != "absent" {
				server.OpenRun(1, grantModelChoice("m"))
			}
			if state == "another tree" {
				server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, false, true)
				sessionID = 2
				server.store = &protocolStore{sessions: map[int64]*sessionwire.SessionRecord{
					2: {ID: 2, RootID: 2},
				}}
			}
			t.Cleanup(func() { endRun(server, 1) })
			sessions := agentv1connect.NewSessionServiceClient(bearerClient(socketTransport(t, server), token))
			_, err := sessions.OpenSession(ctx, &agentv1.OpenSessionRequest{SessionId: sessionID})
			assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
			_, err = client.ReportRunStart(ctx, &agentv1.ReportRunStartRequest{SessionId: sessionID})
			assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
			_, err = client.ReportRunEnd(ctx, &agentv1.ReportRunEndRequest{SessionId: sessionID})
			assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
		})
	}
}

func TestRunReports_EndOnce(t *testing.T) {
	server, client, token, ctx := controlFixture(t)
	model := &protocolModel{response: &llmwire.Response{}}
	server.OpenRun(1, ModelChoice{Model: "m", Client: model})
	run := server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
	_, err := client.ReportRunStart(ctx, &agentv1.ReportRunStartRequest{SessionId: 1})
	require.NoError(t, err)
	_, err = client.ReportRunStart(ctx, &agentv1.ReportRunStartRequest{SessionId: 1})
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	_, err = client.ReportRunEnd(ctx, &agentv1.ReportRunEndRequest{
		SessionId:            1,
		Answered:             true,
		DeferNoticeAnnounced: true,
	})
	require.NoError(t, err)
	report, waitErr := run.Wait(ctx)
	require.NoError(t, waitErr)
	assert.Equal(t, 1, model.closed)
	assert.True(t, report.Answered)
	assert.True(t, report.DeferNoticeAnnounced)
	_, err = client.ReportRunEnd(ctx, &agentv1.ReportRunEndRequest{SessionId: 1})
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	_, err = client.ReportRunStart(ctx, &agentv1.ReportRunStartRequest{SessionId: 1})
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	adapted := agentclient.New(socketTransport(t, server), token)
	_, err = adapted.Model(1).Chat(ctx, llmwire.Request{Model: "m"})
	require.Error(t, err)
	assert.Zero(t, model.calls)
	assert.Nil(t, server.currentGrant(1))
	assert.NotContains(t, server.runs, int64(1))
}
