package sessionevent

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNotification_ContextBelongsOnlyToContextAndWorkingEvents(t *testing.T) {
	t.Parallel()
	for _, notification := range []Notification{
		{Type: NotifyContextChanged},
		{Type: NotifyModelWorking, Attributes: map[string]any{"working": true}},
	} {
		notification.Context = &Context{Used: 50, Max: 100, Available: true}
		require.NoError(t, notification.Validate())
	}

	for _, notification := range []Notification{
		{Type: NotifyMessage, Message: "hello"},
		{Type: NotifyHeartbeat},
		{Type: NotifyStateChanged, Status: StateRunning},
		{Type: NotifyInputReceived, Message: "hello", Source: "user"},
		{Type: NotifySessionCreated, WorkDir: "/project"},
		{Type: NotifySessionCleared, WorkDir: "/project", OldSessionID: 1, NewSessionID: 2},
		{Type: NotifyWaiting, Waiting: []WaitItem{{Kind: WaitSubagent, ChildID: 2}}},
	} {
		notification.Context = &Context{Used: 50, Max: 100, Available: true}
		require.ErrorContains(t, notification.Validate(), "unexpected context")
	}
}
