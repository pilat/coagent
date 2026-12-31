package pipeline

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

type validationCase struct {
	name        string
	image       string
	blocks      []controllerapi.Block
	connections []controllerapi.Connection
	problems    []string
}

func TestValidate(t *testing.T) {
	t.Parallel()

	runValidationCases(t, []validationCase{
		{name: "nothing", problems: []string{": A pipeline has 1 to 30 blocks; this one has 0."}},
		{
			name:        "no image",
			blocks:      []controllerapi.Block{validationPlain("A")},
			connections: []controllerapi.Connection{validationConnection("", "A")},
		},
		{
			name:  "image digest",
			image: "registry.example.com:5000/team/box@sha256:" + strings.Repeat("a", 64),
			blocks: []controllerapi.Block{
				validationPlain("A"),
			},
			connections: []controllerapi.Connection{validationConnection("", "A")},
		},
		{
			name: "image option", image: "--privileged", blocks: []controllerapi.Block{validationPlain("A")},
			connections: []controllerapi.Connection{validationConnection("", "A")},
			problems:    []string{": The image must not start with '-' or contain whitespace."},
		},
		{
			name: "image whitespace", image: "two words", blocks: []controllerapi.Block{validationPlain("A")},
			connections: []controllerapi.Connection{validationConnection("", "A")},
			problems:    []string{": The image must not start with '-' or contain whitespace."},
		},
		{
			name:        "image too long",
			image:       strings.Repeat("a", 513),
			blocks:      []controllerapi.Block{validationPlain("A")},
			connections: []controllerapi.Connection{validationConnection("", "A")},
			problems:    []string{": The image must not be longer than 512 bytes."},
		},
	})
}

func TestValidate_NamesAndInputs(t *testing.T) {
	t.Parallel()

	definition := pipelinetest.Connected("A", ">A")
	definition.Name = "_"
	definition.Inputs = []controllerapi.PipelineInput{{Name: "task", Required: true}, {Name: "Task"}, {Name: "a.b"}}

	assert.Equal(t, []string{
		"The name of a pipeline starts with a letter, has at most 40 letters, digits, spaces, _ or - and does not end with a space.",
		`The input "Task" is named too much like "task": scripts could not tell them apart.`,
		`The name of an input starts with a letter, has at most 40 letters, digits, spaces, _ or - and does not end with a space; "a.b" does not.`,
	}, problemsOfTheWhole(t, definition))
}

func anyModel(string, string) error { return nil }

func validationAI(name string, settings controllerapi.AISettings) controllerapi.Block {
	return controllerapi.Block{Name: name, Kind: controllerapi.BlockKindAI, AI: &settings}
}

func validationPlain(name string) controllerapi.Block {
	return validationAI(name, controllerapi.AISettings{Message: "x"})
}

func validationConnection(from, to string) controllerapi.Connection {
	return controllerapi.Connection{From: from, To: to}
}

func runValidationCases(t *testing.T, tests []validationCase) {
	t.Helper()

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			found := Validate(controllerapi.Pipeline{
				Name: "Test", Image: tc.image, Inputs: []controllerapi.PipelineInput{{Name: "task"}},
				Blocks: tc.blocks, Connections: tc.connections,
			},
				func(model, _ string) error {
					if model == "gone" {
						return errors.New("unknown model: gone")
					}
					return nil
				}, config.CheckBoxImage, anyModel)

			var problems []string
			for _, problem := range found {
				place := problem.Block
				if problem.ConnectionTo != "" {
					place += ">" + problem.ConnectionTo
				}
				problems = append(problems, place+": "+problem.Text)
			}
			assert.Equal(t, tc.problems, problems)
		})
	}
}

func problemsOfTheWhole(t *testing.T, definition controllerapi.Pipeline) []string {
	t.Helper()
	var problems []string
	for _, problem := range Validate(definition, anyModel, config.CheckBoxImage, anyModel) {
		assert.Empty(t, problem.Block)
		problems = append(problems, problem.Text)
	}
	return problems
}
