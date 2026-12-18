package sessionwire

import "fmt"

const (
	SubagentStateSpawned   SubagentState = "spawned"
	SubagentStateRunning   SubagentState = "running"
	SubagentStateCompleted SubagentState = "completed"
	SubagentStateError     SubagentState = "error"
	SubagentStateStopped   SubagentState = "stopped"
	SubagentStateKilled    SubagentState = "killed"
)

const (
	SubagentOutcomeCompleted  SubagentOutcome = "completed"
	SubagentOutcomeError      SubagentOutcome = "error"
	SubagentOutcomeKilled     SubagentOutcome = "killed"
	SubagentOutcomeIncomplete SubagentOutcome = "incomplete"
)

// SubagentState is the durable subagent-link lifecycle vocabulary.
type SubagentState string

// SubagentOutcome is the parent-facing completion vocabulary.
type SubagentOutcome string

// SubagentSpawn describes a subagent to create. Built by the task tool at Execute
// time from its bound parent session id and the call id in context.
type SubagentSpawn struct {
	ParentID       int64  // spawning session id
	AgentType      string // "general" | "explore" | custom subagent name
	AgentModel     string // agent type's model override; "" = none
	Prompt         string // initial task briefing
	Model          string // explicit task model param; "" = daemon resolves
	ReasoningLevel string // "" = inherit parent / default
	Blocking       bool   // true: parent suspends; false: background
	TaskCallID     string // spawning task tool_call id (from CallIDFromContext)
}

// SubagentResult is a snapshot of a child's state, returned by Spawn/Result.
type SubagentResult struct {
	ChildID   int64
	State     SubagentState
	Terminal  bool
	Output    string // final answer text / context note; "" when not terminal
	Iteration int
	Outcome   SubagentOutcome
}

// SubagentStop reports the link state before a stop and whether its subtree was stopped.
// A finished or already stopped child is unchanged and keeps its history.
type SubagentStop struct {
	ChildID int64
	State   SubagentState
	Changed bool
}

// SubagentModelRefusalText keeps the tool and server's candidate refusal identical.
func SubagentModelRefusalText(model string) string {
	return fmt.Sprintf("model %q is not an advertised tagged subagent candidate", model)
}

// FormatSubagentResult uses a neutral label for legacy links with no stored outcome.
func FormatSubagentResult(res SubagentResult) string {
	outcome := string(res.Outcome)
	if outcome == "" {
		outcome = "finished"
	}

	body := res.Output
	if body == "" {
		body = "(no output)"
	}

	return fmt.Sprintf("Subagent #%d %s (%d iterations).\n\n%s", res.ChildID, outcome, res.Iteration, body)
}
