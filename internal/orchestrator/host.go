package orchestrator

import (
	"context"
	"time"
)

const (
	IDListSessions  = "list_sessions"
	IDSendToSession = "send_to_session"
	IDSpawnSession  = "spawn_session"
	IDReadSession   = "read_session"
	IDSubscribe     = "subscribe"
	IDUnsubscribe   = "unsubscribe"
	IDStopSession   = "stop_session"
	IDKillSession   = "kill_session"
	PageRows        = 30
	PageRunes       = 16000
)

// Host rechecks orchestrator mode on every call; stop and kill also require that the caller spawned the target.
type Host interface { //nolint:iface // Implemented by the daemon and agentclient, consumed by builtin and agentserver.
	ListSessions(ctx context.Context, callerID int64, filter string) ([]Entry, int, error)
	SendToSession(ctx context.Context, callerID, targetID int64, message string) (int64, bool, error)
	SpawnSession(ctx context.Context, callerID int64, request SpawnRequest) (int64, string, error)
	ReadSession(ctx context.Context, callerID, targetID int64, latest bool) (Page, error)
	Subscribe(ctx context.Context, callerID, targetID int64) (int64, bool, error)
	Unsubscribe(ctx context.Context, callerID, targetID int64) (int64, bool, error)
	StopSession(ctx context.Context, callerID, targetID int64) (Ended, error)
	KillSession(ctx context.Context, callerID, targetID int64) (Ended, error)
}

// Entry carries a visible root and its watch state for the calling orchestrator.
type Entry struct {
	ID                           int64
	Name                         string
	State                        string
	Activity                     time.Time
	Self                         bool
	Spawned                      bool
	Subscribed, Armed, Signalled bool
}

// SpawnRequest is one spawn_session call. A non-empty Worktree is refused.
// An empty Model or Effort selects the default model or that model's default level.
type SpawnRequest struct {
	Project  string
	Worktree string
	Prompt   string
	Model    string
	Effort   string
}

// Page carries a target's output-log page and the counts relative to this reader.
type Page struct {
	Requested, ID                        int64
	Name, State                          string
	Rows                                 []Row
	Skipped, Remaining, RemainingAnswers int
}

// Row is one labelled output-log row, with any omitted character count.
type Row struct {
	ID            int64
	Kind, Content string
	Clipped       int
	At            time.Time
}

// Ended describes the resolved target and whether its lifecycle command ran.
type Ended struct {
	ID      int64
	State   string
	Running bool
	Changed bool
}
