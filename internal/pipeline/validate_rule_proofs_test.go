package pipeline

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestValidate_EveryCycleNeedsItsOwnLimit(t *testing.T) {
	t.Parallel()
	definition := pipelinetest.Connected("ABC", ">A", "A>B", "B!A", "B>C", "C>A/3")
	problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)

	assert.Equal(t, []controllerapi.PipelineProblem{{
		Block: "A", Text: "A and B can repeat for ever: set a limit on a connection between them.",
	}}, problems)
}

func TestValidate_StartConnectionTakesNoTest(t *testing.T) {
	t.Parallel()
	definition := pipelinetest.Connected("A", ">A")
	definition.Connections[0].Test = &controllerapi.ConnectionTest{
		Value: "ready", Operator: controllerapi.TestIs, Against: "ready",
	}
	problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)

	assert.Equal(t, []controllerapi.PipelineProblem{{
		ConnectionTo: "A", Text: "A connection from the start of the run has no condition.",
	}}, problems)
}

func TestValidate_BlockNamesCannotClaimAnotherBlocksStatus(t *testing.T) {
	t.Parallel()
	definition := controllerapi.Pipeline{
		Name:        "Status",
		Blocks:      []controllerapi.Block{validationPlain("Run"), validationPlain("Run_STATUS")},
		Connections: []controllerapi.Connection{{To: "Run"}, {From: "Run", To: "Run_STATUS"}},
	}
	problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)

	assert.Equal(t, []controllerapi.PipelineProblem{{
		Block: "Run_STATUS", Text: `The name is too much like "Run": scripts could not tell them apart.`,
	}}, problems)
}

func TestValidate_EachTestSideHasItsOwnSizeLimit(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name    string
		value   string
		against string
	}{
		{name: "value", value: strings.Repeat("x", 16385), against: "x"},
		{name: "against", value: "x", against: strings.Repeat("x", 16385)},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := pipelinetest.Connected("AB", ">A", "A>B")
			definition.Connections[1].Test = &controllerapi.ConnectionTest{
				Value: test.value, Operator: controllerapi.TestIs, Against: test.against,
			}
			problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)

			assert.Equal(t, []controllerapi.PipelineProblem{{
				Block: "A", ConnectionTo: "B", Text: "A side of a test takes at most 16384 bytes.",
			}}, problems)
		})
	}
}
