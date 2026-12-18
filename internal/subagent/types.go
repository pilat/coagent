package subagent

import (
	"context"

	"github.com/pilat/coagent/internal/sessionwire"
)

// Link is a durable parent-child relationship and completion obligation.
type Link struct {
	ParentID      int64
	ChildID       int64
	TaskCallID    string
	Blocking      bool
	Depth         int
	State         sessionwire.SubagentState
	DeliveredAt   int64
	CreatedAt     int64
	ActivationSeq int64
	Result        string
	Outcome       sessionwire.SubagentOutcome
}

// Create describes the child session, link, and initial input committed together.
type Create struct {
	ProjectID      int64
	ParentID       int64
	RootID         int64
	AgentType      string
	Model          string
	ReasoningLevel string
	TaskCallID     string
	Blocking       bool
	Depth          int
	State          sessionwire.SubagentState
	InitialInput   string
}

// Store owns subagent links and atomic cross-table lifecycle transitions.
//
//nolint:interfacebloat // Link reads and atomic transitions share one ledger.
type Store interface {
	GetLink(ctx context.Context, childID int64) (*Link, error)
	GetLinkByTaskCallID(ctx context.Context, parentID int64, taskCallID string) (*Link, error)
	ListPendingChildLinks(ctx context.Context, parentID int64) ([]Link, error)
	ListRunningChildLinks(ctx context.Context) ([]Link, error)
	ListUndeliveredParentLinks(ctx context.Context) ([]Link, error)
	MarkLinkStopped(ctx context.Context, childID int64) error
	MakeStoppedLinkResumable(ctx context.Context, childID int64) error
	Create(ctx context.Context, create Create) (int64, error)
	Finalize(ctx context.Context, childID int64, errored bool) (*Link, error)
	FailResume(ctx context.Context, childID int64, reason string) (*Link, error)
	Kill(ctx context.Context, childID int64) error
	Resume(ctx context.Context, childID int64) error
	Rearm(ctx context.Context, childID int64) (bool, error)
	DeliverCompletion(ctx context.Context, link Link, content string) (won bool, err error)
	DeliverBackgroundCompletion(ctx context.Context, link Link, iterations int) (won bool, err error)
}

// Terminal reports whether the current activation has finished.
func (l Link) Terminal() bool {
	switch l.State {
	case sessionwire.SubagentStateCompleted, sessionwire.SubagentStateError, sessionwire.SubagentStateKilled:
		return true
	case sessionwire.SubagentStateSpawned, sessionwire.SubagentStateRunning, sessionwire.SubagentStateStopped:
		return false
	default:
		return false
	}
}

func validState(s sessionwire.SubagentState) bool {
	switch s {
	case sessionwire.SubagentStateSpawned, sessionwire.SubagentStateRunning, sessionwire.SubagentStateCompleted,
		sessionwire.SubagentStateError, sessionwire.SubagentStateStopped, sessionwire.SubagentStateKilled:
		return true
	default:
		return false
	}
}

func validOutcome(o sessionwire.SubagentOutcome) bool {
	switch o {
	case sessionwire.SubagentOutcomeCompleted,
		sessionwire.SubagentOutcomeError,
		sessionwire.SubagentOutcomeKilled,
		sessionwire.SubagentOutcomeIncomplete:
		return true
	default:
		return false
	}
}

func validTerminalLink(state sessionwire.SubagentState, outcome sessionwire.SubagentOutcome) bool {
	switch state {
	case sessionwire.SubagentStateCompleted:
		return outcome == sessionwire.SubagentOutcomeCompleted || outcome == sessionwire.SubagentOutcomeIncomplete
	case sessionwire.SubagentStateError:
		return outcome == sessionwire.SubagentOutcomeError || outcome == sessionwire.SubagentOutcomeIncomplete
	case sessionwire.SubagentStateKilled:
		return outcome == sessionwire.SubagentOutcomeKilled
	case sessionwire.SubagentStateSpawned, sessionwire.SubagentStateRunning, sessionwire.SubagentStateStopped:
		return false
	default:
		return false
	}
}
