package pipeline

import (
	"encoding/json"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
)

const (
	// CountedNow marks the one execution of a block that decides what comes next.
	CountedNow Counted = "now"
	// CountedRound marks an execution before the last way back; it only uses up limits.
	CountedRound Counted = "round"
	// CountedNo marks an execution that running a block again has replaced.
	CountedNo Counted = "no"
)

// Counted is what an execution still means for its run.
type Counted string

// Execution is one carrying-out of a block and what was judged when it ended.
type Execution struct {
	ID        int64
	RunID     int64
	Block     string
	SessionID int64
	State     controllerapi.BlockState
	Counted   Counted
	Held      []string
	DeadEnd   bool
	// Items is the list a group was started with; nil for every other block.
	Items []json.RawMessage
	// GroupID is the execution of the group around the block, and Item the number of the item there.
	GroupID int64
	Item    int
}

// Following returns the executions that stop counting when the block is run again: its own, those of what follows
// it, and the earlier rounds of every block it can lead back to, because those are what has used up the limits.
func Following(definition controllerapi.Pipeline, executions []Execution, block string) []Execution {
	following := findPaths(definition).round(block)
	ledTo := later(definition, block)

	return slices.DeleteFunc(slices.Clone(executions), func(execution Execution) bool {
		return !following[execution.Block] && (!ledTo[execution.Block] || execution.Counted != CountedRound)
	})
}
