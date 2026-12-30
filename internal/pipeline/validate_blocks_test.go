package pipeline

import (
	"testing"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestValidate_BlockNames(t *testing.T) {
	t.Parallel()

	runValidationCases(t, []validationCase{
		{
			name: "names",
			blocks: []controllerapi.Block{
				validationPlain("1st"),
				validationPlain("input"),
				validationPlain("Ends "),
				validationPlain("Run tests"),
				validationPlain("run-tests"),
				validationPlain("Run tests errors"),
			},
			connections: []controllerapi.Connection{
				validationConnection(
					"",
					"1st",
				),
				validationConnection("", "input"),
				validationConnection("", "Ends "),
				validationConnection("", "Run tests"),
				validationConnection("", "run-tests"),
				validationConnection("", "Run tests errors"),
			},
			problems: []string{
				"1st: The name of a block starts with a letter, has at most 40 letters, digits, spaces, _ or - and does not end with a space.",
				`input: The name "input" stands for the inputs of a run.`,
				"Ends : The name of a block starts with a letter, has at most 40 letters, digits, spaces, _ or - and does not end with a space.",
				`run-tests: The name is too much like "Run tests": scripts could not tell them apart.`,
				`Run tests errors: The name is too much like "Run tests": scripts could not tell them apart.`,
			},
		},
	})
}

func TestValidate_BlockSettings(t *testing.T) {
	t.Parallel()

	runValidationCases(t, []validationCase{
		{
			name: "settings",
			blocks: []controllerapi.Block{
				{Name: "A", Kind: controllerapi.BlockKindAI},
				{Name: "B", Kind: "perl"},
				validationAI("C", controllerapi.AISettings{Model: "gone", Message: "x"}),
			},
			connections: pipelinetest.Connected("", ">A", ">B", ">C").Connections,
			problems: []string{
				"A: The message is empty.",
				`B: There is no kind of block called "perl".`,
				"C: unknown model: gone.",
			},
		},
	})
}
