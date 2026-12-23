package agentserver

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
)

type heldCommitStore struct {
	Store
	entered  chan struct{}
	release  chan struct{}
	finished chan struct{}
}

func TestEnd_WaitsForAHandlerInFlight(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, _, token, _ := inProcessControlFixture(t)
		store := holdCommit(server.store)
		server.store = store
		t.Cleanup(func() { closeOnceSignal(store.release) })
		client := agentclient.New(inProcessTransport(server), token)
		committed := deadlineCall(func() error {
			_, err := client.Commit(t.Context(), sessionwire.Commit{SessionID: 1})
			return err
		})
		awaitProtocolSignal(t, store.entered)
		ended := make(chan struct{})
		go func() {
			server.End(token, ErrAgentEnded)
			close(ended)
		}()
		synctest.Wait()
		select {
		case <-ended:
			t.Fatal("End returned while its handler could still write")
		default:
		}
		close(store.release)
		awaitProtocolSignal(t, store.finished)
		require.NoError(t, <-committed)
		awaitProtocolSignal(t, ended)
	})
}

func TestCommit_CancellationReturnsBeforeItsHandlerFinishes(t *testing.T) {
	server, _, token, _ := controlFixture(t)
	store := holdCommit(server.store)
	server.store = store
	t.Cleanup(func() { closeOnceSignal(store.release) })
	client := agentclient.New(socketTransport(t, server), token)
	cancelCommit(t, client, store)
	select {
	case <-store.finished:
		t.Fatal("the held handler finished before it was released")
	default:
	}
	close(store.release)
	awaitProtocolSignal(t, store.finished)
	server.End(token, ErrAgentEnded)
}

func TestEnd_WaitsForACancelledClientsSocketHandler(t *testing.T) {
	server, _, token, _ := controlFixture(t)
	store := holdCommit(server.store)
	server.store = store
	t.Cleanup(func() { closeOnceSignal(store.release) })
	transport := socketTransport(t, server)
	client := agentclient.New(transport, token)
	cancelCommit(t, client, store)
	ended := make(chan bool, 1)
	go func() {
		server.End(token, ErrAgentEnded)
		select {
		case <-store.finished:
			ended <- true
		default:
			ended <- false
		}
	}()
	probe := agentv1connect.NewSessionServiceClient(bearerClient(transport, token))
	waitForRevokedToken(t, probe)
	close(store.release)
	awaitProtocolSignal(t, store.finished)
	select {
	case joined := <-ended:
		require.True(t, joined, "End returned before the cancelled socket handler finished")
	case <-time.After(5 * time.Second):
		t.Fatal("End did not return after the cancelled socket handler finished")
	}
}

func waitForRevokedToken(t *testing.T, client agentv1connect.SessionServiceClient) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	require.Eventually(t, func() bool {
		_, err := client.ListPending(ctx, &agentv1.ListPendingRequest{SessionId: 1})
		return connect.CodeOf(err) == connect.CodeUnauthenticated
	}, 5*time.Second, time.Millisecond, "End did not revoke its token")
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
