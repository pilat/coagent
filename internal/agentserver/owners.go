package agentserver

import (
	"context"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

// Schedules owns timers and recurring rows after the caller has been checked.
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

// Memories owns curated entries scoped by the checked caller's project.
type Memories interface {
	SaveMemory(ctx context.Context, projectID int64, text string) (int64, error)
	DeleteMemory(ctx context.Context, projectID int64, memoryID int64) error
	ListMemoryTexts(ctx context.Context, projectID int64) ([]sessionwire.Memory, error)
}

// MCPServers owns registry rows in a global or checked project scope.
type MCPServers interface {
	ListForProject(ctx context.Context, projectID int64) ([]sessionwire.MCPServer, error)
	Add(ctx context.Context, projectID *int64, server sessionwire.MCPServer) error
	Remove(ctx context.Context, projectID *int64, name string) error
	SetEnabled(ctx context.Context, projectID *int64, name string, enabled bool) error
	ListAll(
		ctx context.Context,
		projectID int64,
	) (globals []sessionwire.MCPServer, project []sessionwire.MCPServer, err error)
}

// Budgets checks the root's current pricing and commits changes with their receipts.
type Budgets interface {
	GetBudget(ctx context.Context, rootID int64) (sessionwire.Budget, bool, error)
	ArmBudget(
		ctx context.Context,
		root *sessionwire.SessionRecord,
		inputID int64,
		limits sessionwire.BudgetLimits,
	) (sessionwire.BudgetChange, error)
	ClearBudget(ctx context.Context, rootID int64, inputID int64) (sessionwire.BudgetChange, error)
}

// Configuration owns secret-safe documents and the process-wide apply slot.
type Configuration interface {
	Read() (string, error)
	Edit(ctx context.Context, sessionID int64, document string) (sessionwire.ConfigEdit, error)
}

// WebSearch owns provider credentials and the configured result ceiling.
type WebSearch interface {
	Search(ctx context.Context, query string, maxResults int) ([]sessionwire.SearchResult, error)
}
