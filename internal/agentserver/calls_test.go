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

type heldCommitStore struct {
	Store
	entered  chan struct{}
	release  chan struct{}
	finished chan struct{}
}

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

func TestEnd_WaitsForAHandlerInFlight(t *testing.T) {
	server, _, token, _ := controlFixture(t)
	store := holdCommit(server.store)
	server.store = store
	t.Cleanup(func() { closeOnceSignal(store.release) })
	client := agentclient.New(socketTransport(t, server), token)
	cancelCommit(t, client, store)
	ended := make(chan struct{})
	go func() {
		server.End(token, ErrAgentEnded)
		close(ended)
	}()
	select {
	case <-ended:
		t.Fatal("End returned while its handler could still write")
	case <-time.After(100 * time.Millisecond):
	}
	close(store.release)
	awaitProtocolSignal(t, store.finished)
	awaitProtocolSignal(t, ended)
}

func holdCommit(store Store) *heldCommitStore {
	return &heldCommitStore{
		Store:    store,
		entered:  make(chan struct{}),
		release:  make(chan struct{}),
		finished: make(chan struct{}),
	}
}

func cancelCommit(t *testing.T, client *agentclient.Client, store *heldCommitStore) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := deadlineCall(func() error {
		_, err := client.Commit(ctx, sessionwire.Commit{SessionID: 1})
		return err
	})
	awaitProtocolSignal(t, store.entered)
	cancel()
	select {
	case err := <-result:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("the canceled client waited for its handler")
	}
}

func (s *heldCommitStore) Commit(_ context.Context, _ sessionwire.Commit) (*sessionwire.CommitResult, error) {
	close(s.entered)
	<-s.release
	close(s.finished)
	return &sessionwire.CommitResult{}, nil
}

func closeOnceSignal(signal chan struct{}) {
	select {
	case <-signal:
	default:
		close(signal)
	}
}
