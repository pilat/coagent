package pipeline

import (
	"strings"
	"testing"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestValidate_MessageReferenceLimit(t *testing.T) {
	t.Parallel()

	runValidationCases(t, []validationCase{
		{
			name: "twenty references fit",
			blocks: []controllerapi.Block{validationAI("A", controllerapi.AISettings{
				Message: strings.Repeat("{{input.task}}", 20),
			})},
			connections: []controllerapi.Connection{validationConnection("", "A")},
		},
		{
			name: "twenty one references do not fit",
			blocks: []controllerapi.Block{validationAI("A", controllerapi.AISettings{
				Message: strings.Repeat("{{input.task}}", 21),
			})},
			connections: []controllerapi.Connection{validationConnection("", "A")},
			problems:    []string{"A: The message names 21 values; at most 20 fit."},
		},
	})
}

func TestValidate_TestValueReferenceLimit(t *testing.T) {
	t.Parallel()
	runValidationCases(t, []validationCase{
		{
			name:        "twenty test references fit",
			blocks:      pipelinetest.Connected("AB").Blocks,
			connections: testReferenceConnections(20),
		},
		{
			name:        "twenty one test references do not fit",
			blocks:      pipelinetest.Connected("AB").Blocks,
			connections: testReferenceConnections(21),
			problems:    []string{"A>B: The test after A names 21 values; at most 20 fit."},
		},
	})
}

func TestValidate_MessageReferences(t *testing.T) {
	t.Parallel()

	runValidationCases(t, []validationCase{
		{
			name: "every reference to an earlier block",
			blocks: []controllerapi.Block{validationPlain("Run tests"), validationAI("Fix", controllerapi.AISettings{
				Message: "{{input.task}} {{ Run tests }} {{Run tests.errors}} {{Run tests.status}} {{Run tests.log}} {{Run tests.json.a.0}}",
			})},
			connections: []controllerapi.Connection{
				validationConnection("", "Run tests"),
				validationConnection("Run tests", "Fix"),
			},
		},
		{
			name: "references to nothing",
			blocks: []controllerapi.Block{
				validationAI("A", controllerapi.AISettings{Message: "{{B}} {{A}} {{Gone}} {{input}} {{input.other}}"}),
				validationAI(
					"B",
					controllerapi.AISettings{Message: "{{A.size}} {{A.json}} {{A.status.x}} {{A.json..x}}"},
				),
			},
			connections: []controllerapi.Connection{validationConnection("", "A"), validationConnection("A", "B")},
			problems: []string{
				`A: The message names "B", which is no block that can run before.`,
				`A: The message names "A", which is no block that can run before.`,
				`A: The message names "Gone", which is no block that can run before.`,
				`A: The message names the input "", which the pipeline does not have.`,
				`A: The message names the input "other", which the pipeline does not have.`,
				`B: The message asks "A" for something else than .errors, .status, .log or .json with a path.`,
				`B: The message asks "A" for something else than .errors, .status, .log or .json with a path.`,
				`B: The message asks "A" for something else than .errors, .status, .log or .json with a path.`,
				`B: The message asks "A" for something else than .errors, .status, .log or .json with a path.`,
			},
		},
		{
			name: "a message may name a block that runs before only in a later round",
			blocks: []controllerapi.Block{
				validationAI(
					"I",
					controllerapi.AISettings{Message: "{{input.task}} {{L.errors}}"},
				),
				validationPlain("L"),
			},
			connections: pipelinetest.Connected("", ">I", "I>L", "L!I/2").Connections,
		},
	})
}

func testReferenceConnections(count int) []controllerapi.Connection {
	definition := pipelinetest.Connected("AB", ">A", "A>B")
	definition.Connections[1].Test = &controllerapi.ConnectionTest{
		Value: strings.Repeat("{{A}}", count), Operator: controllerapi.TestIs, Against: "done",
	}
	return definition.Connections
}
