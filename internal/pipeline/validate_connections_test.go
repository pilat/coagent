package pipeline

import (
	"testing"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestValidate_Connections(t *testing.T) {
	t.Parallel()

	runValidationCases(t, []validationCase{
		{
			name:   "connections",
			blocks: pipelinetest.Connected("ABCD").Blocks,
			connections: append(
				pipelinetest.Connected("", "!A", "A>B", "A!B", "C>X", ">B/2", "A!C/101").Connections,
				controllerapi.Connection{From: "B", To: "C", On: "maybe", Test: &controllerapi.ConnectionTest{
					Value: "{{C}} {{A.size}} {{B.json}} {{input.gone}} {{B.json.x}}", Operator: "like",
				}},
			),
			problems: []string{
				">A: A connection from the start of the run has no condition.",
				`A>B: There is more than one connection from "A".`,
				`C>X: A connection leads to "X", which is no block.`,
				">B: A connection from the start of the run has no condition.",
				"A>C: A limit is 1 to 100 times.",
				`B>C: There is no outcome called "maybe".`,
				`B>C: There is no comparison called "like".`,
				`B>C: The test after B names "C", which is no block that can run before.`,
				`B>C: The test after B asks "A" for something else than .errors, .status, .log or .json with a path.`,
				`B>C: The test after B asks "B" for something else than .errors, .status, .log or .json with a path.`,
				`B>C: The test after B names the input "gone", which the pipeline does not have.`,
				"D: No path leads here from the start of the run.",
			},
		},
	})
}

func TestValidate_WaysBack(t *testing.T) {
	t.Parallel()

	runValidationCases(t, []validationCase{
		{
			name:        "a repair with a limit",
			blocks:      pipelinetest.Connected("ILPF").Blocks,
			connections: pipelinetest.Connected("", ">I", "I>L", "L>P", "L!F/2", "F>L").Connections,
		},
		{
			name:        "straight back with a limit",
			blocks:      pipelinetest.Connected("ILP").Blocks,
			connections: pipelinetest.Connected("", ">I", "I>L", "L>P", "L!I/2").Connections,
		},
		{
			name:        "back into the middle",
			blocks:      pipelinetest.Connected("ABCD").Blocks,
			connections: pipelinetest.Connected("", ">A", "A>B", "B>C", "C>D", "C!B/1").Connections,
		},
		{
			name:        "for ever",
			blocks:      pipelinetest.Connected("ILFR").Blocks,
			connections: pipelinetest.Connected("", ">I", "I>L", "L!F", "F>L", ">R", "R!R").Connections,
			problems: []string{
				"L: L and F can repeat for ever: set a limit on a connection between them.",
				"R: R can repeat for ever: set a limit on a connection between them.",
			},
		},
		{
			name:        "a circle with two ways in",
			blocks:      pipelinetest.Connected("ABC").Blocks,
			connections: pipelinetest.Connected("", ">A", "A>B", "A!C", "B>C", "C>B/3").Connections,
			problems: []string{
				"B: B and C lead back to each other, but a run can come in at more than one of them. " +
					"Let the way back lead to the one block that every path to the others passes.",
			},
		},
	})
}
