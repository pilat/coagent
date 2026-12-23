//go:build integration

package agentserver

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Real HTTP cancellation returns before its handler; in-process calls cannot.
// Socket I/O prevents advancing this private timer with the fake clock.
func TestRun_WaitJoinsAHandlerInFlight(t *testing.T) {
	server, control, token, _ := controlFixture(t)
	store := holdCommit(server.store)
	server.store = store
	t.Cleanup(func() { closeOnceSignal(store.release) })
	model := &protocolModel{}
	server.OpenRun(1, ModelChoice{Model: "m", Client: model})
	run := server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
	stream := attachControl(t.Context(), t, control)
	defer stream.Close()
	_, err := stream.Receive()
	require.NoError(t, err)
	client := agentclient.New(socketTransport(t, server), token)
	cancelCommit(t, client, store)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	joined := deadlineCall(func() error {
		_, err := run.Wait(ctx)
		return err
	})
	stop, err := stream.Receive()
	require.NoError(t, err)
	require.NotNil(t, stop.GetStop())
	_, err = control.ReportRunEnd(t.Context(), &agentv1.ReportRunEndRequest{SessionId: 1})
	require.NoError(t, err)
	timer := time.NewTimer(stopTimeout + time.Second)
	defer timer.Stop()
	select {
	case err := <-joined:
		t.Fatalf("Wait returned before its handler finished: %v", err)
	case <-timer.C:
	}
	assertNoOverdue(t, server.tokenControl(token).overdue)
	assert.Zero(t, model.closed, "the provider must stay open until its handler joins")
	close(store.release)
	awaitProtocolSignal(t, store.finished)
	require.NoError(t, <-joined)
	assert.Equal(t, 1, model.closed)
}
