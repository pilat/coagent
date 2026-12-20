package daemon

import (
	"context"

	"connectrpc.com/connect/v2"
)

type harnessAgentTransport struct {
	connect.Transport
	connection context.Context
}

type harnessAgentStream struct {
	connect.ClientStream
	cancel context.CancelFunc
	stop   func() bool
}

// NewClientStream links active handlers to the connection's cancellation.
func (t *harnessAgentTransport) NewClientStream(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
	if t.connection.Err() != nil {
		return nil, connect.Errorf(connect.CodeUnavailable, "agent connection cut: %v", t.connection.Err())
	}
	ctx, cancel := context.WithCancel(ctx)
	stop := t.onDisconnect(cancel)
	stream, err := t.Transport.NewClientStream(ctx, spec)
	if err != nil {
		stop()
		cancel()
		return nil, err
	}
	return &harnessAgentStream{
		ClientStream: stream,
		cancel:       cancel,
		stop:         stop,
	}, nil
}

func (t *harnessAgentTransport) onDisconnect(cancel context.CancelFunc) func() bool {
	return context.AfterFunc(t.connection, cancel)
}

// Close releases the call without invalidating the agent's token.
func (s *harnessAgentStream) Close() error {
	s.stop()
	s.cancel()
	return s.ClientStream.Close()
}
