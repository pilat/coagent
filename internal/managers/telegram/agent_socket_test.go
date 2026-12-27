package telegram

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/daemon"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/localapi"
	"github.com/pilat/coagent/internal/sessionwire"
)

type telegramEnvironment struct {
	environment.Service
	program func(ctx context.Context, token string) error
}

type telegramAgent struct {
	cancel  context.CancelFunc
	started chan struct{}
	done    chan struct{}
	err     error
}

type telegramAgentTransport struct {
	connect.Transport
	connection context.Context
}

type telegramAgentStream struct {
	connect.ClientStream
	cancel context.CancelFunc
	stop   func() bool
}

func (t telegramAgentTransport) NewClientStream(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
	if t.connection.Err() != nil {
		return nil, t.connection.Err()
	}
	ctx, cancel := context.WithCancel(ctx)
	stop := t.cancelOnDisconnect(cancel)
	stream, err := t.Transport.NewClientStream(ctx, spec)
	if err != nil {
		stop()
		cancel()
		return nil, err
	}
	return &telegramAgentStream{ClientStream: stream, cancel: cancel, stop: stop}, nil
}

func (t telegramAgentTransport) cancelOnDisconnect(cancel context.CancelFunc) func() bool {
	return context.AfterFunc(t.connection, cancel)
}

func (s *telegramAgentStream) Close() error {
	s.stop()
	s.cancel()
	return s.ClientStream.Close()
}

func (e *telegramEnvironment) StartAgent(_ sessionwire.Tree, token string) environment.Agent {
	ctx, cancel := context.WithCancel(context.Background())
	a := &telegramAgent{cancel: cancel, started: make(chan struct{}), done: make(chan struct{})}
	close(a.started)
	go func() {
		defer close(a.done)
		defer cancel()
		a.err = e.program(ctx, token)
	}()
	return a
}

func (a *telegramAgent) Done() <-chan struct{}    { return a.done }
func (a *telegramAgent) Started() <-chan struct{} { return a.started }

func (*telegramEnvironment) PrepareBoxes(context.Context) error { return nil }

func (a *telegramAgent) Err() error {
	select {
	case <-a.done:
		return a.err
	default:
		return nil
	}
}
func (*telegramAgent) Stale() bool { return false }
func (a *telegramAgent) Kill()     { a.cancel() }

func telegramAgentSocket(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "coagent-telegram-wire-")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(dir)) })
	return filepath.Join(dir, "agent.sock")
}

func serveTelegramAgents(t *testing.T, service *daemon.Service, socket string) {
	t.Helper()
	listener, err := localapi.ListenUnix(t.Context(), socket)
	require.NoError(t, err)
	path, err := coagenthome.Join(coagenthome.RuntimeDirName, coagenthome.AgentSocketFileName)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.Symlink(socket, path))
	go func() {
		err := service.ServeAgents(listener)
		if !errors.Is(err, http.ErrServerClosed) {
			require.NoError(t, err)
		}
	}()
}
