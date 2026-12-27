package agentserver

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionevent"
)

func TestEmit_MasksTheMessage(t *testing.T) {
	const registered = "made-up-event-secret"
	logger.SetRedactedValues([]string{registered})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	store, _, _, root := protocolDatabase(t)
	var observed sessionevent.Notification
	server := New(store, eventFunc(func(id int64, event sessionevent.Notification) {
		assert.Equal(t, root, id)
		observed = event
	}), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	client := agentclient.New(socketTransport(t, server), openTestTree(t, server, root))
	client.Events(root).
		Emit(sessionevent.Notification{Type: sessionevent.NotifyMessage, Message: "notice " + registered})
	assert.Equal(t, sessionevent.NotifyMessage, observed.Type)
	assert.Equal(t, "notice [REDACTED]", observed.Message)
}

func TestChat_MasksAProvidersError(t *testing.T) {
	const registered = "made-up-provider-secret"
	logger.SetRedactedValues([]string{registered})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	for _, cause := range []error{errors.New("unavailable"), context.Canceled, context.DeadlineExceeded} {
		for _, overHTTP := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/http=%t", cause, overHTTP), func(t *testing.T) {
				store, _, _, root := protocolDatabase(t)
				server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
				server.OpenRun(
					root,
					ModelChoice{
						Model:  "m",
						Client: &protocolModel{err: fmt.Errorf("provider %s: %w", registered, cause)},
					},
				)
				t.Cleanup(func() { endRun(server, root) })
				client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, root))
				_, err := client.Model(root).Chat(t.Context(), llmwire.Request{Model: "m"})
				require.Error(t, err)
				assert.NotContains(t, err.Error(), registered)
				assert.Equal(t, "provider [REDACTED]: "+cause.Error(), err.Error())
				for _, identity := range []error{context.Canceled, context.DeadlineExceeded} {
					assert.Equal(t, errors.Is(cause, identity), errors.Is(err, identity))
				}
			})
		}
	}
}
