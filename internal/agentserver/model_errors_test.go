package agentserver

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/llmwire"
)

func TestChat_ErrorsKeepTheirText(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		for _, cause := range []error{
			errors.New(`progress 100%: %s %w %% {"error":"provider refused"}`),
			context.Canceled,
			context.DeadlineExceeded,
		} {
			name := map[bool]string{false: "inprocess", true: "http"}[overHTTP] + "/" + cause.Error()
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				wrapped := fmt.Errorf("provider request: %w", cause)
				server := New(&protocolStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
				server.OpenRun(1, ModelChoice{Model: "m", Client: &protocolModel{err: wrapped}})
				client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, 1)).Model(1)
				_, err := client.Chat(t.Context(), llmwire.Request{Model: "m"})
				require.EqualError(t, err, wrapped.Error())
				if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
					assert.ErrorIs(t, err, cause)
				}
			})
		}
	}
}

func TestChat_CancelReachesTheProviderCall(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			t.Parallel()
			started, ended, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
			defer close(release)
			server := New(&protocolStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			server.OpenRun(1, ModelChoice{Model: "m", Client: &protocolModel{
				chat: func(ctx context.Context) (*llmwire.Response, error) {
					close(started)
					<-ctx.Done()
					close(ended)
					<-release
					return nil, ctx.Err()
				},
			}})
			client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, 1)).Model(1)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			result := make(chan error, 1)
			go func() {
				_, err := client.Chat(ctx, llmwire.Request{Model: "m"})
				result <- err
			}()
			awaitModelSignal(t, started)
			cancel()
			awaitModelSignal(t, ended)
			if !overHTTP {
				select {
				case err := <-result:
					t.Fatalf("in-process call returned before the provider returned: %v", err)
				default:
				}
			}
			release <- struct{}{}
			select {
			case err := <-result:
				require.ErrorIs(t, err, context.Canceled)
			case <-time.After(5 * time.Second):
				t.Fatal("cancelled call did not return")
			}
		})
	}
}

func awaitModelSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal("model call did not advance")
	}
}
