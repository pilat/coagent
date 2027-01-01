package agentserver

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionwire"
)

type endReportReadFailureStore struct {
	Store
	reads int
}

func TestReportRunEnd_DoesNotReadTheStore(t *testing.T) {
	server, client, _, ctx := controlFixture(t)
	server.OpenRun(1, grantModelChoice("m"))
	run := server.Activate(1, sessionwire.Opening{
		Record: &sessionwire.SessionRecord{ID: 1},
	}, true, true)
	store := &endReportReadFailureStore{Store: server.store}
	server.store = store
	_, err := client.ReportRunEnd(ctx, &agentv1.ReportRunEndRequest{
		SessionId: 1,
	})
	require.NoError(t, err, "an activated run must end even when session reads fail")
	assert.Zero(t, store.reads, "the activated run already binds the session and control")
	report, waitErr := run.Wait(ctx)
	require.NoError(t, waitErr)
	assert.Empty(t, report.RunError)
	assert.Empty(t, report.OpenError)
	assert.NotContains(t, server.runs, int64(1))
}

func TestReportRunEnd_RefusesAnotherTreesActivatedRun(t *testing.T) {
	server, client, _, ctx := controlFixture(t)
	otherToken := openTestTree(t, server, 2)
	t.Cleanup(func() { server.End(otherToken, ErrAgentEnded) })
	server.OpenRun(2, grantModelChoice("m"))
	t.Cleanup(func() { endRun(server, 2) })
	run := server.Activate(2, sessionwire.Opening{
		Record: &sessionwire.SessionRecord{
			ID:     2,
			RootID: 2,
		},
	}, true, true)
	store := &endReportReadFailureStore{Store: server.store}
	server.store = store
	_, err := client.ReportRunEnd(ctx, &agentv1.ReportRunEndRequest{SessionId: 2})
	require.Error(t, err)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	require.ErrorContains(t, err, "session 2 has no activated run")
	assert.Zero(t, store.reads)
	assert.Contains(t, server.runs, int64(2))
	other := agentv1connect.NewAgentServiceClient(bearerClient(socketTransport(t, server), otherToken))
	_, err = other.ReportRunEnd(ctx, &agentv1.ReportRunEndRequest{
		SessionId: 2,
	})
	require.NoError(t, err)
	report, waitErr := run.Wait(ctx)
	require.NoError(t, waitErr)
	assert.Empty(t, report.RunError)
	assert.Empty(t, report.OpenError)
}

func (s *endReportReadFailureStore) GetSession(context.Context, int64) (*sessionwire.SessionRecord, error) {
	s.reads++
	return nil, assert.AnError
}
