package controllerapi

import "time"

const (
	RunRunning   RunState = "running"
	RunSucceeded RunState = "succeeded"
	RunFailed    RunState = "failed"
	RunStopped   RunState = "stopped"
)

const (
	BlockRunning BlockState = "running"
	BlockDone    BlockState = "done"
	BlockFailed  BlockState = "failed"
	BlockStopped BlockState = "stopped"
	// BlockSkipped means the settled connections did not allow the block to start.
	BlockSkipped BlockState = "skipped"
)

const (
	StartedByOperator = "operator"
	// StartedBySchedule identifies a run started by the server's schedule pass.
	StartedBySchedule = "schedule"
	// StartedByChat identifies a run started by its project's chat.
	StartedByChat = "chat"
	// StartedByAppPrefix stands before the app's id.
	StartedByAppPrefix = "app:"
)

// RunState is where a run stands.
type RunState string

// BlockState is where one execution of a block stands.
type BlockState string

// Run is one launch of a pipeline.
type Run struct {
	ID           int64      `json:"id"`
	PipelineID   int64      `json:"pipeline_id"`
	PipelineName string     `json:"pipeline_name"`
	Image        string     `json:"image,omitempty"`
	WorkDir      string     `json:"work_dir"`
	ProjectName  string     `json:"project_name"`
	Title        string     `json:"title,omitempty"`
	State        RunState   `json:"state"`
	StartedBy    string     `json:"started_by"`
	StartedAt    time.Time  `json:"started_at"`
	EndedAt      *time.Time `json:"ended_at,omitempty"`
	// Executions holds those that count now, at most one for each block, in the order they began. Of what is inside a
	// group it holds only the blocks at work.
	Executions []BlockExecution `json:"executions"`
}

// RunSummary is what a list of pipelines shows of a run.
type RunSummary struct {
	ID        int64      `json:"id"`
	State     RunState   `json:"state"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
}

// BlockExecution is one carrying-out of a block in a run.
type BlockExecution struct {
	ID    int64      `json:"id"`
	Block string     `json:"block"`
	State BlockState `json:"state"`
	// SessionID is the root that carries out an AI block, 0 for a command or a group.
	SessionID int64 `json:"session_id,omitempty"`
	// ExitStatus is nil unless a command ended by itself.
	ExitStatus *int       `json:"exit_status,omitempty"`
	Reason     string     `json:"reason,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	EndedAt    *time.Time `json:"ended_at,omitempty"`
	// Attempt counts how often the run has carried out the block up to this execution; skipping it is no attempt.
	Attempt int `json:"attempt"`
	// Held names the blocks that the end led to.
	Held []string `json:"held,omitempty"`
	// DeadEnd means that something should have followed and nothing did.
	DeadEnd bool `json:"dead_end,omitempty"`
	// Earlier marks an execution of an earlier round, or one that running a block again has replaced.
	Earlier bool `json:"earlier,omitempty"`
	// GroupID is the execution of the group around the block, and Item the number of the item there, from 1.
	GroupID int64 `json:"group_id,omitempty"`
	Item    int   `json:"item,omitempty"`
	// Items holds the first line of each item of a group, one empty text when it has no list; nil in a list of runs.
	Items []string `json:"items,omitempty"`
}

// RunDetails is a run with the pipeline it walks, its inputs and every execution, the newest last.
type RunDetails struct {
	Run        Run               `json:"run"`
	Pipeline   Pipeline          `json:"pipeline"`
	Inputs     map[string]string `json:"inputs"`
	Executions []BlockExecution  `json:"executions"`
}

// RunQuery selects one page of runs, newest first; zero values select everything.
type RunQuery struct {
	// StartKey selects the run a client's key started; empty selects every run.
	StartKey string `json:"start_key"`
	// WorkDirs limits the runs to these projects; nil means every project.
	WorkDirs   []string `json:"work_dirs"`
	PipelineID int64    `json:"pipeline_id"`
	State      RunState `json:"state"`
	BeforeID   int64    `json:"before_id"`
	Limit      int      `json:"limit"`
}

// RunStart launches a pipeline. A repeated IdempotencyKey of the same client starts nothing.
type RunStart struct {
	PipelineID     int64             `json:"pipeline_id"`
	Inputs         map[string]string `json:"inputs"`
	IdempotencyKey string            `json:"idempotency_key"`
}

// BlockOutput is the end of what a command block wrote.
type BlockOutput struct {
	RunID        int64  `json:"run_id"`
	Content      []byte `json:"content"`
	OmittedBytes int64  `json:"omitted_bytes"`
}

// Ended reports whether nothing of the run works any more.
func (s RunState) Ended() bool { return s != RunRunning }

// Ended reports whether the execution is over.
func (s BlockState) Ended() bool { return s != BlockRunning }
