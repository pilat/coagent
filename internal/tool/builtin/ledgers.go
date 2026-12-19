package builtin

import (
	"context"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

// Schedules records timers and recurring work for the calling session.
type Schedules interface {
	AddSleep(
		ctx context.Context,
		sessionID int64,
		callID string,
		wakeAt time.Time,
		result string,
	) (sessionwire.CreatedSchedule, error)
	AddRecurring(
		ctx context.Context,
		sessionID int64,
		cronExpr string,
		inputMessage string,
		fresh bool,
	) (sessionwire.CreatedSchedule, error)
	ListSchedules(ctx context.Context, sessionID int64) ([]sessionwire.Schedule, error)
	RemoveSchedule(ctx context.Context, sessionID int64, scheduleID int64) error
}

// BackgroundWaits reports whether a producer still owes the calling session a completion.
type BackgroundWaits interface {
	HasPendingBackgroundWait(ctx context.Context, sessionID int64) (bool, error)
}

// Memories addresses curated entries in the calling session's project.
type Memories interface {
	SaveMemory(ctx context.Context, sessionID int64, text string) (int64, error)
	DeleteMemory(ctx context.Context, sessionID int64, memoryID int64) error
	ListMemories(ctx context.Context, sessionID int64) ([]sessionwire.Memory, error)
}

// MCPRegistry changes global definitions or definitions in the calling session's project.
type MCPRegistry interface {
	AddMCPServer(
		ctx context.Context,
		sessionID int64,
		callID string,
		global bool,
		server sessionwire.MCPServer,
	) (string, error)
	RemoveMCPServer(ctx context.Context, sessionID int64, callID string, global bool, name string) (string, error)
	SetMCPServerEnabled(
		ctx context.Context,
		sessionID int64,
		callID string,
		global bool,
		name string,
		enabled bool,
	) (string, error)
	ListMCPServers(ctx context.Context, sessionID int64) (globals []MCPServerEntry, project []MCPServerEntry, err error)
}

// Budgets changes the calling root's one-shot checkpoint and returns its committed receipt.
type Budgets interface {
	GetBudget(ctx context.Context, sessionID int64) (sessionwire.Budget, bool, error)
	ArmBudget(
		ctx context.Context,
		sessionID int64,
		callID string,
		limits sessionwire.BudgetLimits,
	) (sessionwire.BudgetChange, error)
	ClearBudget(ctx context.Context, sessionID int64, callID string) (sessionwire.BudgetChange, error)
}

// Ledgers supplies the server-owned state used by built-in tools.
type Ledgers interface {
	Schedules
	BackgroundWaits
	Memories
	MCPRegistry
	Budgets
}

// SentFileChecker checks file bytes against credentials retained by the server.
type SentFileChecker interface {
	SentFileHasSecret(ctx context.Context, sessionID int64, content []byte) (bool, error)
}

// MCPServerEntry exposes launch facts without environment-variable values.
type MCPServerEntry struct {
	Name     string
	Command  string
	Args     []string
	EnvNames []string
	Enabled  bool
}
