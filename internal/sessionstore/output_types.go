package sessionstore

import (
	"errors"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

// ModelInputGenerationAttribute is reserved for host-owned generation state;
// output producers cannot set it.
const ModelInputGenerationAttribute = "model_input_generation"

const killedReason = "killed"

const (
	outputAttributeName    = "name"
	outputAttributeWorkDir = "work_dir"
	outputSourceAgent      = "agent"
	outputSourceScheduler  = "scheduler"
)

var (
	ErrOutputConflict = errors.New("session output identity conflict")
	ErrOutputNotRoot  = errors.New("session output belongs to a subagent")
)

type OutputDraft struct {
	SessionID     int64
	Type          sessionwire.OutputType
	Content       string
	Attributes    map[string]any
	SourceKey     string
	ReleasesInput bool
	CreatedAt     time.Time
}

type RootCreate struct {
	ProjectID      int64
	Model          string
	ReasoningLevel string
	Attributes     map[string]any
	Input          Input // The first input when Content is set; SessionID is filled in.
	Watcher        int64 // When set, gets a one-shot watch on the new root.
	Name           string
	WorkDir        string
}
