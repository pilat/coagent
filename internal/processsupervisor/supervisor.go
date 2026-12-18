package processsupervisor

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

const (
	// BackgroundProcessLimit bounds advertised processes owned by one session.
	BackgroundProcessLimit = 4
	// ForegroundCandidateLimit bounds unadvertised processes owned by one session.
	ForegroundCandidateLimit = 1
	// TailPreviewLines bounds completion previews.
	TailPreviewLines = 50
	// TailPreviewBytes bounds completion previews after line selection.
	TailPreviewBytes   = 8 * 1024
	joinGrace          = 10 * time.Second
	drainTimeout       = 5 * time.Second
	outputSizeFlush    = 2 * time.Second
	finalizeAttempts   = 3
	finalizeRetryDelay = 150 * time.Millisecond
)

var (
	// ErrSlotLimit reports that a session has exhausted its background slots.
	ErrSlotLimit = errors.New("background process slot limit reached for session")
	// ErrCandidateLimit reports that a session already owns a foreground candidate.
	ErrCandidateLimit = errors.New("foreground candidate limit reached for session")
	// ErrClosed reports that the supervisor or the named session no longer accepts processes.
	ErrClosed = errors.New("background processes can no longer be started for this session")
)

// Ledger scopes durable process facts to their owning session; an already recorded cause wins at finalization.
type Ledger interface {
	RegisterProcess(context.Context, int64, sessionwire.Process) error
	UpdateProcessOutput(context.Context, int64, string, int64) error
	AdvertiseProcess(context.Context, int64, string) (bool, error)
	FinalizeProcess(context.Context, int64, string, sessionwire.ProcessEnd) (sessionwire.Process, error)
	ListRunningProcesses(context.Context, int64) ([]sessionwire.Process, error)
	GetProcess(context.Context, int64, string) (sessionwire.Process, error)
}

// Supervisor owns live process groups and admission across sessions; the server retains their ledger rows.
type Supervisor struct {
	mu         sync.Mutex
	outputRoot string
	live       map[int64]int
	background map[int64]int
	candidates map[int64]int
	tracked    map[string]*Process
	killed     map[int64]bool
	ids        int64
	closed     bool
	changed    chan struct{}
}

// New constructs a process supervisor; an empty output root disables launches.
func New(outputRoot string) *Supervisor {
	return &Supervisor{
		outputRoot: outputRoot,
		live:       make(map[int64]int),
		background: make(map[int64]int),
		candidates: make(map[int64]int),
		tracked:    make(map[string]*Process),
		killed:     make(map[int64]bool),
		changed:    make(chan struct{}),
	}
}

// Session binds ownership and the ledger used for every later transition of its processes.
func (s *Supervisor) Session(ledger Ledger, projectID, sessionID int64) *Processes {
	return &Processes{
		supervisor: s,
		ledger:     ledger,
		projectID:  projectID,
		sessionID:  sessionID,
	}
}
