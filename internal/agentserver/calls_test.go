package agentserver

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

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
