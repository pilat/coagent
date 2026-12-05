package managercontrol

import (
	"context"
	"encoding/json"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionevent"
)

type Backend interface {
	CreateSession(context.Context, int64, string, string, string, map[string]any) (int64, error)
	SendToSessionResolved(context.Context, int64, string, string) (int64, error)
	SpawnForApp(context.Context, string, string, string, string) (int64, error)
	SendForApp(context.Context, string, int64, string, string) (int64, error)
	StopForApp(context.Context, string, int64) (int64, error)
	KillForApp(context.Context, string, int64) (int64, error)
	TurnOver(context.Context, int64) (int64, bool, error)
	SetModel(context.Context, int64, string, string) error
	HasActiveLoop(int64) bool
	NotifySession(int64, sessionevent.Notification)
	SessionStatus(context.Context, int64) (controllerapi.SessionStatusInfo, error)
	transcriptRenderer
}

// transcriptRenderer turns stored transcript rows into what a chat client displays.
type transcriptRenderer interface {
	TrailCalls(json.RawMessage, string) []controllerapi.ToolCallInfo
	CompactionSummary(string) (string, bool)
}
