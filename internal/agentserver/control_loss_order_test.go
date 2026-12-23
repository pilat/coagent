package agentserver

import (
	"context"
	"io"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
)

type deferredControlLoss struct {
	connect.Transport
	cut    <-chan struct{}
	opened chan heldControlStream
}

type heldControlStream struct {
	stream connect.ClientStream
	cancel context.CancelFunc
}

type deferredControlStream struct {
	connect.ClientStream
	cut      <-chan struct{}
	received bool
}

func TestRunEnd_AControlStreamLossCannotBecomeASessionError(t *testing.T) {
	server := New(&protocolStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	token := openTestTree(t, server, 1)
	t.Cleanup(func() { server.End(token, ErrAgentEnded) })
	server.OpenRun(1, grantModelChoice("m"))
	run := server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
	cut := make(chan struct{})
	transport := deferredControlLoss{
		Transport: protocolTransport(t, server, true),
		cut:       cut,
		opened:    make(chan heldControlStream, 1),
	}
	client := agentclient.New(transport, token)
	tree := make(chan struct{})
	followed := make(chan error, 1)
	go func() {
		followed <- client.Follow(t.Context(), func(message *agentv1.AttachResponse) {
			require.NotNil(t, message.GetTree())
			close(tree)
		})
	}()
	stream := <-transport.opened
	t.Cleanup(func() {
		stream.cancel()
		_ = stream.stream.Close()
	})
	awaitProtocolSignal(t, tree)
	close(cut)
	require.ErrorIs(t, <-followed, io.ErrUnexpectedEOF)
	commands := server.treeControl(1)
	require.True(t, server.Attached(token))
	assertNoOverdue(t, commands.overdue)
	err := client.ReportRunEnd(t.Context(), 1, sessionwire.RunEnd{RunError: "context canceled"})
	require.Error(t, err, "a control stream loss must not be accepted as a session error")
	require.Contains(t, server.runs, int64(1))
	stream.cancel()
	require.NoError(t, stream.stream.Close())
	server.End(token, ErrAgentEnded)
	_, err = run.Wait(t.Context())
	require.ErrorIs(t, err, ErrAgentEnded)
}

func (t deferredControlLoss) NewClientStream(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
	if spec.Procedure != agentv1connect.AgentServiceAttachProcedure {
		return t.Transport.NewClientStream(ctx, spec)
	}

	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stream, err := t.Transport.NewClientStream(ctx, spec)
	if err != nil {
		cancel()
		return nil, err
	}

	t.opened <- heldControlStream{stream: stream, cancel: cancel}
	return &deferredControlStream{ClientStream: stream, cut: t.cut}, nil
}

func (s *deferredControlStream) Receive(message any) error {
	if !s.received {
		err := s.ClientStream.Receive(message)
		s.received = err == nil
		return err
	}

	<-s.cut
	return io.ErrUnexpectedEOF
}

func (*deferredControlStream) Close() error { return nil }
