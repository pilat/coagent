package progress

import "time"

type Context struct {
	Used        int
	Max         int
	Approximate bool
	Available   bool
	// Parts is a len/4 estimate by request part; nil without a live runner.
	Parts map[string]int
}

type Usage struct {
	PromptTokens     int
	CompletionTokens int
	CacheReadTokens  int
	CacheWriteTokens int
	CostUSD          float64
	Available        bool
}

type TodoItem struct {
	ID       string
	Content  string
	Status   string
	Priority string
}

type WaitingItem struct {
	Kind        string
	Description string
	WakeAt      *time.Time
}

type Budget struct {
	State             string
	Generation        int64
	CostLimitUSD      *float64
	CostUsedUSD       *float64
	CostRemainingUSD  *float64
	DurationLimit     *time.Duration
	Elapsed           *time.Duration
	DurationRemaining *time.Duration
	FiredReason       string
}

// ProcessStatus is one live background Bash process in operator-visible
// status. Command text and captured output never appear here.
type ProcessStatus struct {
	ProcessID  string
	OwnerID    int64
	Owner      string
	State      string
	Elapsed    time.Duration
	DeadlineAt time.Time
	OutputSize int64
}

type Snapshot struct {
	RootID              int64
	Revision            string
	RuntimeState        string
	PersistedReason     string
	ObservedAt          time.Time
	Model               string
	RecordedModel       string // Set only when the root's recorded model is no longer configured.
	RootIteration       int
	ChildCount          int
	ChildIterations     int
	Context             Context
	Lifetime            Usage
	EpisodeElapsed      *time.Duration
	Todos               []TodoItem
	Waiting             []WaitingItem
	ActiveSubagents     int
	BackgroundSubagents int
	BackgroundProcesses []ProcessStatus
	Budget              *Budget
}

// TodoCounts applies the operator-visible arithmetic: active counts only
// in_progress, remaining counts everything not finished (pending, in_progress,
// and any unknown persisted status), done counts completed, and cancelled is
// reported separately so a cancelled item never reads as success.
//
//nolint:nonamedreturns // Four same-typed counters are ambiguous without names.
func (s Snapshot) TodoCounts() (active, remaining, done, cancelled int) {
	for _, item := range s.Todos {
		switch item.Status {
		case "completed":
			done++
		case "cancelled":
			cancelled++
		case "in_progress":
			active++
			remaining++
		default:
			remaining++
		}
	}

	return active, remaining, done, cancelled
}
