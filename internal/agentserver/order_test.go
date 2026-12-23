package agentserver

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

type cancelAfterCommit struct {
	*sessionstore.Store
	cancel context.CancelFunc
}

type emitOrderFixture struct {
	server   *Server
	client   *agentclient.Client
	store    *sessionstore.Store
	ctx      context.Context
	root     int64
	token    string
	entered  chan struct{}
	release  chan struct{}
	returned chan struct{}
	mu       sync.Mutex
	order    []string
}

func TestCommit_CancellationAfterStorageKeepsTheCommit(t *testing.T) {
	t.Parallel()
	store, _, _, root := protocolDatabase(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	server := New(
		&cancelAfterCommit{Store: store, cancel: cancel},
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
		nil,
	)
	token := openTestTree(t, server, root)
	client := agentclient.New(socketTransport(t, server), token)
	result, err := client.Commit(ctx, sessionwire.Commit{
		SessionID: root, Messages: []*transcript.Message{{Role: "assistant", Content: "landed"}},
	})
	// Cancellation can win the reply after storage has already committed.
	if err != nil {
		require.ErrorIs(t, err, context.Canceled)
	} else {
		require.NotNil(t, result)
		require.Len(t, result.MessageIDs, 1)
	}

	require.ErrorIs(t, ctx.Err(), context.Canceled)
	server.tokenControl(token).calls.Wait()
	messages, err := store.LoadActiveMessages(t.Context(), root)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	if result != nil {
		assert.Equal(t, result.MessageIDs[0], messages[0].ID)
	}
	assert.Equal(t, "landed", messages[0].Content)
}

func TestEmit_StaysOrderedAfterACommitCancelsItsCaller(t *testing.T) {
	t.Parallel()
	f := newEmitOrderFixture(t)
	f.assertEmitWaitsForHandler(t)
	_, err := f.client.Commit(f.ctx, sessionwire.Commit{
		SessionID: f.root, Messages: []*transcript.Message{{Role: "assistant", Content: "landed"}},
	})
	if err != nil {
		require.ErrorIs(t, err, context.Canceled)
	}

	require.ErrorIs(t, f.ctx.Err(), context.Canceled)
	f.server.tokenControl(f.token).calls.Wait()
	messages, err := f.store.LoadActiveMessages(t.Context(), f.root)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	assert.Equal(t, "landed", messages[0].Content)

	f.client.Events(f.root).Emit(
		sessionevent.Notification{Type: sessionevent.NotifyModelWorking, Attributes: map[string]any{"working": false}},
	)
	f.assertOrder(t)
}

func newEmitOrderFixture(t *testing.T) *emitOrderFixture {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	store, _, _, root := protocolDatabase(t)
	f := &emitOrderFixture{
		ctx:      ctx,
		store:    store,
		root:     root,
		entered:  make(chan struct{}),
		release:  make(chan struct{}),
		returned: make(chan struct{}),
	}
	decorated := &cancelAfterCommit{Store: store, cancel: func() {
		f.appendOrder("commit")
		cancel()
	}}
	f.server = New(decorated, eventFunc(func(_ int64, event sessionevent.Notification) {
		f.handleEvent(t, event)
	}), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	f.token = openTestTree(t, f.server, root)
	f.client = agentclient.New(socketTransport(t, f.server), f.token)
	t.Cleanup(func() {
		select {
		case <-f.release:
		default:
			close(f.release)
		}
	})

	return f
}

func (f *emitOrderFixture) handleEvent(t *testing.T, event sessionevent.Notification) {
	t.Helper()

	if event.Message == "first" {
		close(f.entered)
		<-f.release
		f.appendOrder("first")

		return
	}

	assert.Equal(t, sessionevent.NotifyModelWorking, event.Type)
	assert.Equal(t, map[string]any{"working": false}, event.Attributes)
	f.appendOrder("closing")
}

func (f *emitOrderFixture) assertEmitWaitsForHandler(t *testing.T) {
	t.Helper()
	go func() {
		f.client.Events(f.root).Emit(sessionevent.Notification{Type: sessionevent.NotifyMessage, Message: "first"})
		close(f.returned)
	}()
	awaitProtocolSignal(t, f.entered)

	select {
	case <-f.returned:
		t.Fatal("Emit returned while the server was still handling its event")
	default:
	}

	close(f.release)
	awaitProtocolSignal(t, f.returned)
}

func (f *emitOrderFixture) appendOrder(value string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, value)
}

func (f *emitOrderFixture) assertOrder(t *testing.T) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	assert.Equal(t, []string{"first", "commit", "closing"}, f.order)
}

func (s *cancelAfterCommit) Commit(ctx context.Context, commit sessionwire.Commit) (*sessionwire.CommitResult, error) {
	result, err := s.Store.Commit(ctx, commit)
	if err == nil {
		s.cancel()
	}

	return result, err
}

func awaitProtocolSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for protocol handler")
	}
}
