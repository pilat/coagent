package pipeline

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

const (
	nextRunning   = controllerapi.RunRunning
	nextSucceeded = controllerapi.RunSucceeded
	nextFailed    = controllerapi.RunFailed
	nextStopped   = controllerapi.RunStopped
)

type nextCase struct {
	name       string
	definition controllerapi.Pipeline
	executions string
	start      string
	skip       string
	round      string
	state      controllerapi.RunState
}

func TestNext_Starts(t *testing.T) {
	t.Parallel()
	line := pipelinetest.Connected("AB", ">A", "A>B")
	sideBySide := pipelinetest.Connected("AB", ">A", ">B")

	testNextCases(t, []nextCase{
		{name: "the start holds", definition: line, start: "A", state: nextRunning},
		{name: "success goes on", definition: line, executions: "A:done>B", start: "B", state: nextRunning},
		{name: "side by side", definition: sideBySide, start: "AB", state: nextRunning},
	})
}

func TestNext_Joins(t *testing.T) {
	t.Parallel()
	join := pipelinetest.Connected("ABC", ">A", ">B", "A>C", "B>C")

	testNextCases(t, []nextCase{
		{name: "a join waits for every block", definition: join, executions: "A:done>C B:running", state: nextRunning},
		{name: "a join starts once", definition: join, executions: "A:done>C B:done>C", start: "C", state: nextRunning},
		{
			name: "a join needs every block that was carried out", definition: join, executions: "A:failed! B:done>C",
			skip: "C", state: nextFailed,
		},
		{name: "a join that has run", definition: join, executions: "A:done>C B:done>C C:done", state: nextSucceeded},
	})
}

func TestNext_AlternativeBranches(t *testing.T) {
	t.Parallel()
	either := pipelinetest.Connected("LPF", ">L", "L>P", "L!F", "F>P")

	testNextCases(t, []nextCase{
		{
			name:       "a repair on the side: success",
			definition: either,
			executions: "L:done>P",
			start:      "P",
			skip:       "F",
			state:      nextRunning,
		},
		{
			name:       "a repair on the side: failure",
			definition: either,
			executions: "L:failed>F",
			start:      "F",
			state:      nextRunning,
		},
		{
			name:       "a repair on the side leads there, too",
			definition: either,
			executions: "L:failed>F F:done>P",
			start:      "P",
			state:      nextRunning,
		},
		{
			name: "a repair on the side that fails", definition: either, executions: "L:failed>F F:failed!", skip: "P",
			state: nextFailed,
		},
	})
}

func TestNext_AlternativeJoins(t *testing.T) {
	t.Parallel()
	review := pipelinetest.Connected("RMCX", ">R", "R>M", "R>C", "M>X", "C>X")

	testNextCases(t, []nextCase{
		{
			name:       "one of two ways is taken",
			definition: review,
			executions: "R:done>M",
			start:      "M",
			skip:       "C",
			state:      nextRunning,
		},
		{
			name: "and what follows both runs after it", definition: review, executions: "R:done>M C:skipped M:done>X",
			start: "X", state: nextRunning,
		},
		{name: "none is taken", definition: review, executions: "R:done", skip: "MCX", state: nextSucceeded},
	})
}

func TestNext_Skipping(t *testing.T) {
	t.Parallel()
	behind := pipelinetest.Connected("LTDP", ">L", ">D", "L>T", "T>P", "D>P")
	optional := pipelinetest.Connected("LRDP", ">L", ">D", "L!R", "R>P", "L>P", "D>P")
	afterNested := pipelinetest.Connected("ABCDE", ">A", "A>B", "B>C", "C!B/2", "C>D", "D!A/2", "D>E", "A>E")
	chain := pipelinetest.Connected("ABCD", ">A", "A!B", "B>C", "C>D")

	testNextCases(t, []nextCase{
		{
			name: "a failure before a skipped block still refuses", definition: behind,
			executions: "L:failed! D:done>P", skip: "TP", state: nextFailed,
		},
		{
			name: "a skipped block that was not needed does not", definition: optional,
			executions: "L:done>P D:done>P", start: "P", skip: "R", state: nextRunning,
		},
		{
			name: "a failure in a loop before skipped blocks still refuses", definition: afterNested,
			executions: "A:done>B,E B:failed!", skip: "CDE", state: nextFailed,
		},
		{name: "skipping spreads", definition: chain, executions: "A:done", skip: "BCD", state: nextSucceeded},
	})
}

func TestNext_Branches(t *testing.T) {
	t.Parallel()
	branch := pipelinetest.Connected("ABCD", ">A", "A>B", "A!C", "A*D")

	testNextCases(t, []nextCase{
		{
			name:       "success takes its branch",
			definition: branch,
			executions: "A:done>B,D",
			start:      "BD",
			skip:       "C",
			state:      nextRunning,
		},
		{
			name:       "failure takes its branch",
			definition: branch,
			executions: "A:failed>C,D",
			start:      "CD",
			skip:       "B",
			state:      nextRunning,
		},
		{
			name: "nothing holds after a stopped block", definition: branch, executions: "A:stopped", skip: "BCD",
			state: nextStopped,
		},
	})
}

func TestNext_RunState(t *testing.T) {
	t.Parallel()
	line := pipelinetest.Connected("AB", ">A", "A>B")
	branch := pipelinetest.Connected("ABCD", ">A", "A>B", "A!C", "A*D")
	sideBySide := pipelinetest.Connected("AB", ">A", ">B")

	testNextCases(t, []nextCase{
		{
			name: "a failure nobody handles fails the run", definition: line, executions: "A:failed!", skip: "B",
			state: nextFailed,
		},
		{
			name: "a handled failure does not", definition: branch, executions: "A:failed>C,D B:skipped C:done D:done",
			state: nextSucceeded,
		},
		{
			name:       "the handler's own failure does",
			definition: branch,
			executions: "A:failed>C,D B:skipped C:failed! D:done",
			state:      nextFailed,
		},
		{name: "stopped beats failed", definition: sideBySide, executions: "A:failed! B:stopped", state: nextStopped},
	})
}

func names(blocks []controllerapi.Block) string {
	var result string
	for _, block := range blocks {
		result += block.Name
	}
	return result
}

// executed reads "A:done>B,C" as this round's execution of A that led to B and C; "~B" is one of an earlier round and
// "!" at the end marks a dead end.
func executed(text string) []Execution {
	var executions []Execution
	for word := range strings.FieldsSeq(text) {
		execution := Execution{Counted: CountedNow}
		word, execution.DeadEnd = strings.CutSuffix(word, "!")
		ended, held, leads := strings.Cut(word, ">")
		if leads {
			execution.Held = strings.Split(held, ",")
		}
		name, state, _ := strings.Cut(ended, ":")
		execution.Block, execution.State = name, controllerapi.BlockState(state)
		if earlierRound, found := strings.CutPrefix(name, "~"); found {
			execution.Block, execution.Counted = earlierRound, CountedRound
		}
		executions = append(executions, execution)
	}
	return executions
}

func testNextCases(t *testing.T, cases []nextCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			move := Next(tc.definition, executed(tc.executions))
			assert.Equal(t, tc.start, names(move.Start), "started")
			assert.Equal(t, tc.skip, names(move.Skip), "skipped")
			assert.Equal(t, tc.round, strings.Join(move.Round, " "), "earlier round")
			assert.Equal(t, tc.state, move.State)
		})
	}
}
