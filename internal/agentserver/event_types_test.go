package agentserver

import (
	"encoding/json"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionevent"
)

func TestEmit_RefusesAnEventTypeTheLoopDoesNotEmit(t *testing.T) {
	for _, kind := range []sessionevent.NotificationType{
		sessionevent.NotifyMessage, sessionevent.NotifyHeartbeat, sessionevent.NotifyStateChanged,
		sessionevent.NotifyInputReceived, sessionevent.NotifySessionCreated, sessionevent.NotifySessionCleared,
		sessionevent.NotifyWaiting, sessionevent.NotifyModelWorking, sessionevent.NotifyContextChanged, "",
	} {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			event := sessionevent.Notification{Type: kind}
			allowed := false
			if kind == sessionevent.NotifyMessage {
				allowed, event.Message = true, "loop message"
			}
			if kind == sessionevent.NotifyHeartbeat || kind == sessionevent.NotifyContextChanged {
				allowed = true
			}
			if kind == sessionevent.NotifyModelWorking {
				allowed, event.Attributes = true, map[string]any{"working": true}
			}

			if allowed {
				require.NoError(t, event.Validate())
			}
			received := 0
			server := New(
				&protocolStore{},
				eventFunc(func(int64, sessionevent.Notification) { received++ }),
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
			client := agentv1connect.NewSessionServiceClient(
				bearerClient(socketTransport(t, server), openTestTree(t, server, 1)),
			)
			payload, err := json.Marshal(event)
			require.NoError(t, err)
			_, err = client.Emit(t.Context(), &agentv1.EmitRequest{SessionId: 1, Notification: payload})
			if allowed {
				require.NoError(t, err)
				assert.Equal(t, 1, received)
				return
			}

			require.Error(t, err)
			assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
			assert.Zero(t, received)
		})
	}
}
