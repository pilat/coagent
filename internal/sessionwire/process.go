package sessionwire

import (
	"errors"
	"regexp"
	"time"
)

// ProcessIDPrefix distinguishes process IDs from operating-system PIDs.
const ProcessIDPrefix = "bgp_"

const (
	// MaxProcessOutputBytes is the per-process output file limit.
	MaxProcessOutputBytes = 100 * 1024 * 1024
	// OutputPreviewBytes bounds captured text on both sides of the agent protocol.
	OutputPreviewBytes   = 8 * 1024
	PreviewText          = "text"
	PreviewEmpty         = "empty"
	PreviewBinaryOmitted = "binary_omitted"
	NothingCaptured      = "nothing was captured: the command printed no text to stdout or stderr"
)

const (
	ProcessStateRunning             ProcessState = "running"
	ProcessStateCompleted           ProcessState = "completed"
	ProcessStateFailed              ProcessState = "failed"
	ProcessStateTimedOut            ProcessState = "timed_out"
	ProcessStateOutputLimitExceeded ProcessState = "output_limit_exceeded"
	ProcessStateOutputDrainTimeout  ProcessState = "output_drain_timeout"
	ProcessStateCancelled           ProcessState = "cancelled"
	ProcessStateInterrupted         ProcessState = "interrupted"
)

const (
	ProcessIntentNone           ProcessIntent = ""
	ProcessIntentDeadline       ProcessIntent = "deadline"
	ProcessIntentOutputLimit    ProcessIntent = "output_limit_exceeded"
	ProcessIntentSessionStopped ProcessIntent = "session_stopped"
	ProcessIntentSessionKilled  ProcessIntent = "session_killed"
	ProcessIntentAgentCancelled ProcessIntent = "agent_cancelled"
	ProcessIntentDaemonShutdown ProcessIntent = "daemon_shutdown"
)

var (
	// ErrProcessNotFound hides whether a process is absent or belongs to another session.
	ErrProcessNotFound = errors.New("background process not found")
	processIDPattern   = regexp.MustCompile(`^bgp_\d+_\d+$`)
)

// ProcessState is the durable process lifecycle vocabulary.
type ProcessState string

// ProcessIntent is a terminal cause recorded before Wait observes an outcome.
// Natural exit wins only when no intent was recorded.
type ProcessIntent string

// Process is the durable background-process ledger row.
type Process struct {
	// Command is held only in memory and is not stored in the ledger.
	Command       string
	ID            string
	SessionID     int64
	RootSessionID int64
	ToolCallID    string
	OutputPath    string
	Deadline      time.Time
	CreatedAt     time.Time
	AdvertisedAt  *time.Time
	OutputSize    int64
	ExitCode      *int
	HostIntent    ProcessIntent
	State         ProcessState
	FinishedAt    *time.Time
}

// ValidProcessID refuses names that could change the server-derived output path.
func ValidProcessID(id string) bool { return processIDPattern.MatchString(id) }

// ValidProcessEndState accepts only recorded terminal outcomes, never an unfinished or unknown state.
func ValidProcessEndState(state ProcessState) bool {
	switch state {
	case ProcessStateCompleted, ProcessStateFailed, ProcessStateTimedOut, ProcessStateOutputLimitExceeded,
		ProcessStateOutputDrainTimeout, ProcessStateCancelled, ProcessStateInterrupted:
		return true
	case ProcessStateRunning:
		return false
	}

	return false
}

// IntentToState maps a recorded host intent to the terminal state it decides.
func IntentToState(intent ProcessIntent) ProcessState {
	switch intent {
	case ProcessIntentDeadline:
		return ProcessStateTimedOut
	case ProcessIntentOutputLimit:
		return ProcessStateOutputLimitExceeded
	case ProcessIntentSessionStopped, ProcessIntentSessionKilled, ProcessIntentAgentCancelled:
		return ProcessStateCancelled
	case ProcessIntentDaemonShutdown:
		return ProcessStateInterrupted
	case ProcessIntentNone:
		return ProcessStateFailed
	default:
		return ProcessStateFailed
	}
}

// Terminal reports whether the process reached a terminal state.
func (s ProcessState) Terminal() bool {
	return s != ProcessStateRunning
}

// WakeSuppressed reports whether deliberate cancellation suppresses this process's wake event.
func (p Process) WakeSuppressed() bool {
	return p.HostIntent == ProcessIntentSessionStopped || p.HostIntent == ProcessIntentSessionKilled ||
		p.HostIntent == ProcessIntentAgentCancelled
}
