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

func TestCommit_CancelledRightAfterItLandsReturnsItsResult(t *testing.T) {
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
	client := agentclient.New(server.Transport(), openTestTree(t, server, root))
	result, err := client.Commit(ctx, sessionwire.Commit{
		SessionID: root, Messages: []*transcript.Message{{Role: "assistant", Content: "landed"}},
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, result.MessageIDs, 1)
	require.ErrorIs(t, ctx.Err(), context.Canceled)
	messages, err := store.LoadActiveMessages(t.Context(), root)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	assert.Equal(t, result.MessageIDs[0], messages[0].ID)
	assert.Equal(t, "landed", messages[0].Content)
}

func TestEmit_ReturnsAfterTheServerHandledIt(t *testing.T) {
	t.Parallel()
	entered, release, returned := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	var order []string
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	appendOrder := func(value string) {
		mu.Lock()
		defer mu.Unlock()
		order = append(order, value)
	}
	store := &protocolStore{onCommit: func(context.Context, sessionwire.Commit) (*sessionwire.CommitResult, error) {
		appendOrder("commit")
		cancel()
		return &sessionwire.CommitResult{}, nil
	}}
	server := New(store, eventFunc(func(_ int64, event sessionevent.Notification) {
		if event.Message == "first" {
			close(entered)
			<-release
			appendOrder("first")
			return
		}

		assert.Equal(t, sessionevent.NotifyModelWorking, event.Type)
		assert.Equal(t, map[string]any{"working": false}, event.Attributes)
		appendOrder("closing")
	}), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	client := agentclient.New(server.Transport(), openTestTree(t, server, 1))
	sink := client.Events(1)
	go func() {
		sink.Emit(sessionevent.Notification{Type: sessionevent.NotifyMessage, Message: "first"})
		close(returned)
	}()
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	awaitProtocolSignal(t, entered)
	select {
	case <-returned:
		t.Fatal("Emit returned while the server was still handling its event")
	default:
	}

	close(release)
	awaitProtocolSignal(t, returned)
	_, err := client.Commit(ctx, sessionwire.Commit{SessionID: 1})
	require.NoError(t, err)
	require.ErrorIs(t, ctx.Err(), context.Canceled)
	sink.Emit(
		sessionevent.Notification{Type: sessionevent.NotifyModelWorking, Attributes: map[string]any{"working": false}},
	)
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{"first", "commit", "closing"}, order)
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
