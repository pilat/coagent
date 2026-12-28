package controllerapi

const (
	// BlockKindAI is a block that one session carries out.
	BlockKindAI BlockKind = "ai"
	// StartConditionRunStarted lets a block start when its run starts.
	StartConditionRunStarted StartCondition = "run_started"
)

// BlockKind names what carries out a block.
type BlockKind string

// StartCondition names what has to be true for a block to start.
type StartCondition string

// Block is one block of a project's pipeline.
type Block struct {
	Kind           BlockKind      `json:"kind"`
	StartCondition StartCondition `json:"start_condition"`
	// Model is the model an AI block runs on when CreateSession names none; empty when none is configured.
	Model string `json:"model,omitempty"`
}
