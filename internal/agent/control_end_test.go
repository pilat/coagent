package agent

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
)

type endingControlServer struct {
	Server
	follow func(ctx context.Context, consume func(message *agentv1.AttachResponse)) error
}

func TestAgent_RunReturnsItsControlOutcome(t *testing.T) {
	cause := errors.New("control connection lost")

	for _, test := range []struct {
		name     string
		shutdown bool
		cancel   bool
		stream   error
		want     error
	}{
		{name: "shutdown", shutdown: true},
		{name: "cancelled caller", cancel: true, stream: context.Canceled},
		{name: "broken stream", stream: cause, want: cause},
		{name: "unexpected end", want: io.ErrUnexpectedEOF},
		{name: "remote cancellation", stream: context.Canceled, want: context.Canceled},
	} {
		t.Run(test.name, func(t *testing.T) {
			script, build := newScriptedServer(t)
			server := &endingControlServer{
				Server: script,
				follow: func(_ context.Context, consume func(*agentv1.AttachResponse)) error {
					if test.shutdown {
						consume(&agentv1.AttachResponse{
							Message: &agentv1.AttachResponse_Shutdown{Shutdown: &agentv1.Shutdown{}},
						})
					}

					return test.stream
				},
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			if test.cancel {
				cancel()
			}

			err := New(server, build).Run(ctx)
			if test.want != nil {
				require.ErrorIs(t, err, test.want)
				require.ErrorContains(t, err, "follow agent control stream")

				return
			}

			require.NoError(t, err)
		})
	}
}

func (s *endingControlServer) Follow(ctx context.Context, consume func(*agentv1.AttachResponse)) error {
	return s.follow(ctx, consume)
}
