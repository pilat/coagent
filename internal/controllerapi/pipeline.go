package controllerapi

import "time"

const (
	// BlockKindAI is a block that one session carries out.
	BlockKindAI BlockKind = "ai"
	// BlockKindBash, BlockKindPython and BlockKindJavaScript are command blocks: a program that runs in the box.
	BlockKindBash       BlockKind = "bash"
	BlockKindPython     BlockKind = "python"
	BlockKindJavaScript BlockKind = "javascript"
)

const (
	// OnSuccess is what an empty outcome means, too.
	OnSuccess ConnectionOutcome = "success"
	OnFailure ConnectionOutcome = "failure"
	// OnAlways means success and failure, but not a stopped or skipped block.
	OnAlways ConnectionOutcome = "always"
)

const (
	TestIs          TestOperator = "is"
	TestIsNot       TestOperator = "is not"
	TestContains    TestOperator = "contains"
	TestContainsNot TestOperator = "does not contain"
	// TestGreater and TestLess compare numbers and are false when either side is none.
	TestGreater TestOperator = "greater than"
	TestLess    TestOperator = "less than"
)

const (
	// SavedByOperator is an ordinary save through the operator API.
	SavedByOperator = "operator"
	// SavedByChat is the project's chat.
	SavedByChat = "chat"
)

// BlockKind names what carries out a block.
type BlockKind string

// ConnectionOutcome names the end of the earlier block that a connection is for.
type ConnectionOutcome string

// TestOperator names how a connection's test compares.
type TestOperator string

// Pipeline is what a project can run. Its JSON is the one written form of a pipeline; what the server adds for
// readers is left out of it.
type Pipeline struct {
	Name        string             `json:"name"`
	Image       string             `json:"image,omitempty"`
	Inputs      []PipelineInput    `json:"inputs"`
	Schedules   []PipelineSchedule `json:"schedules"`
	Blocks      []Block            `json:"blocks"`
	Connections []Connection       `json:"connections"`

	ID      int64  `json:"-"`
	WorkDir string `json:"-"`
	// Revision grows with each save, from 1.
	Revision  int64     `json:"-"`
	UpdatedAt time.Time `json:"-"`
	// LastRun is nil while the pipeline has never run.
	LastRun *RunSummary `json:"-"`
	SavedBy string      `json:"-"`
	// Previous is the last definition saved by the operator, with the current ID and revision for Undo.
	// It is nil after an operator save or when only the chat has saved this pipeline.
	Previous *Pipeline `json:"-"`
}

// PipelineInput is a named text that a run is started with.
type PipelineInput struct {
	Name      string `json:"name"`
	Required  bool   `json:"required,omitempty"`
	Multiline bool   `json:"multiline,omitempty"`
	Help      string `json:"help,omitempty"`
}

// PipelineSchedule starts a run whenever its five-field expression is due; Cron is unique in the pipeline.
type PipelineSchedule struct {
	Cron     string            `json:"cron"`
	TimeZone string            `json:"time_zone,omitempty"`
	Inputs   map[string]string `json:"inputs,omitempty"`
	Paused   bool              `json:"paused,omitempty"`

	NextAt    *time.Time `json:"-"`
	LastRunID int64      `json:"-"`
	Note      string     `json:"-"`
}

// Block is one block of a pipeline; its name is unique there.
type Block struct {
	Name     string         `json:"name"`
	Kind     BlockKind      `json:"kind"`
	AI       *AISettings    `json:"ai,omitempty"`
	Script   string         `json:"script,omitempty"`
	Position *BlockPosition `json:"position,omitempty"`

	// RunningModel and RunningEffort are what an AI block starts on now.
	RunningModel  string `json:"-"`
	RunningEffort string `json:"-"`
}

// AISettings is what the operator set for an AI block; an empty model or effort leaves the server's default.
type AISettings struct {
	Model        string `json:"model,omitempty"`
	Effort       string `json:"effort,omitempty"`
	Instructions string `json:"instructions,omitempty"`
	// Message is the template of the session's first message.
	Message string `json:"message"`
}

// BlockPosition is where a drawing shows the block; the server only keeps it.
type BlockPosition struct {
	X int32 `json:"x"`
	Y int32 `json:"y"`
}

// Connection lets block To start after block From; an empty From is the start of the run.
type Connection struct {
	From string            `json:"from,omitempty"`
	To   string            `json:"to"`
	On   ConnectionOutcome `json:"on,omitempty"`
	Test *ConnectionTest   `json:"test,omitempty"`
	// Limit is how often the connection may hold in one run; 0 means no limit.
	Limit int `json:"limit,omitempty"`
}

// ConnectionTest compares data of the run with a fixed text.
type ConnectionTest struct {
	Value    string       `json:"value"`
	Operator TestOperator `json:"operator"`
	Against  string       `json:"against"`
}

// PipelineProblem is one broken rule; an empty Block means the pipeline as a whole.
type PipelineProblem struct {
	Block string `json:"block,omitempty"`
	// ConnectionTo is set when the problem is the connection from Block to that block; Block is then empty for
	// the start of the run.
	ConnectionTo string `json:"connection_to,omitempty"`
	Text         string `json:"text"`
}

// Settings returns the block's AI settings, empty when it has none.
func (b Block) Settings() AISettings {
	if b.AI == nil {
		return AISettings{}
	}

	return *b.AI
}

// Command reports whether a program carries out the block.
func (k BlockKind) Command() bool {
	return k == BlockKindBash || k == BlockKindPython || k == BlockKindJavaScript
}
