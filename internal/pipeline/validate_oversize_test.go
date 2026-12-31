package pipeline

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
)

func TestValidate_OverBlockLimitStopsValidation(t *testing.T) {
	t.Parallel()
	definition := validationChain(3000)
	document, err := json.Marshal(definition)
	require.NoError(t, err)
	problems := validatePromptly(t, definition)

	assert.Equal(t, []controllerapi.PipelineProblem{{
		Text: "A pipeline has 1 to 30 blocks; this one has 3000.",
	}, {
		Text: fmt.Sprintf("The pipeline takes %d bytes; at most 131072 fit.", len(document)),
	}}, problems)
}

func TestValidate_OverDocumentLimitStopsValidation(t *testing.T) {
	t.Parallel()
	definition := validationChain(30)
	for range 6000 {
		definition.Connections = append(definition.Connections, controllerapi.Connection{
			From: "Block29", To: "Block0",
		})
	}

	connections, err := json.Marshal(definition.Connections)
	require.NoError(t, err)
	require.Greater(t, len(connections), 128*1024)
	document, err := json.Marshal(definition)
	require.NoError(t, err)
	problems := validatePromptly(t, definition)

	assert.Equal(t, []controllerapi.PipelineProblem{{
		Text: fmt.Sprintf("The pipeline takes %d bytes; at most 131072 fit.", len(document)),
	}}, problems)
}

func TestValidate_OverLimitStillChecksIndependentRules(t *testing.T) {
	t.Parallel()
	definition := validationChain(31)
	definition.Image = "--privileged"
	definition.Inputs = []controllerapi.PipelineInput{{Name: "bad.name"}}
	problems := validatePromptly(t, definition)

	assert.Equal(t, []controllerapi.PipelineProblem{
		{
			Text: "A pipeline has 1 to 30 blocks; this one has 31.",
		},
		{
			Text: "The image must not start with '-' or contain whitespace.",
		},
		{
			Text: `The name of an input starts with a letter, has at most 40 letters, digits, spaces, _ or - and does not end with a space; "bad.name" does not.`,
		},
	}, problems)
}

func TestValidate_OverLimitChecksBlocksInputsAndBothLimits(t *testing.T) {
	t.Parallel()
	definition := validationChain(31)
	definition.Name = "_"
	definition.Inputs = []controllerapi.PipelineInput{{Name: "task", Help: strings.Repeat("x", 128*1024)}}
	definition.Blocks[0].Name = "_"
	definition.Blocks[0].AI = &controllerapi.AISettings{
		Model: "gone", Instructions: strings.Repeat("x", 16385), Message: strings.Repeat("x", 16385),
	}
	definition.Blocks[1].Kind = "perl"
	definition.Blocks[2].AI.Message = "{{input.missing}} {{Absent}}"
	problems := Validate(definition, func(model, _ string) error {
		if model == "gone" {
			return fmt.Errorf("unknown model: %s", model)
		}
		return nil
	}, config.CheckBoxImage, anyModel)

	require.Len(t, problems, 9)
	for i, want := range []string{
		"The name of a pipeline", "1 to 30 blocks", "at most 131072 fit",
		"The name of a block", "unknown model: gone", "instructions take 16385 bytes",
		"message takes 16385 bytes", `no kind of block called "perl"`, `names the input "missing"`,
	} {
		assert.Contains(t, problems[i].Text, want)
	}
}

func validationChain(count int) controllerapi.Pipeline {
	definition := controllerapi.Pipeline{Name: "Too large"}
	addBlocks(&definition, count)

	for i := 1; i < len(definition.Connections); i++ {
		definition.Connections[i].From = definition.Blocks[i-1].Name
	}

	return definition
}
