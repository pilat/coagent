package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestValues_Environment(t *testing.T) {
	t.Parallel()

	definition := pipelinetest.Connected("ABCDE", ">A", ">D", "A>B", "B>C", "C>E", "E!C/1")
	definition.Blocks[0].Name = "Run my-tests"
	definition.Connections[0].To = "Run my-tests"
	definition.Connections[2].From = "Run my-tests"
	definition.Inputs = []controllerapi.PipelineInput{{Name: "task"}, {Name: "not given"}}
	status := 0
	hostile := "$(touch /tmp/x) `id` \"quoted\" 'single' \\ \n; false {{input.task}}"

	assert.Equal(t, map[string]string{
		"COAGENT_INPUT_TASK":                hostile,
		"COAGENT_INPUT_NOT_GIVEN":           "",
		"COAGENT_BLOCK_RUN_MY_TESTS":        "ok" + hostile,
		"COAGENT_BLOCK_RUN_MY_TESTS_ERRORS": "warning",
		"COAGENT_BLOCK_RUN_MY_TESTS_STATUS": "0",
		"COAGENT_BLOCK_B":                   "",
		"COAGENT_BLOCK_B_ERRORS":            "",
		"COAGENT_BLOCK_B_STATUS":            "",
		"COAGENT_BLOCK_C":                   "",
		"COAGENT_BLOCK_C_ERRORS":            "",
		"COAGENT_BLOCK_C_STATUS":            "",
		"COAGENT_BLOCK_E":                   "",
		"COAGENT_BLOCK_E_ERRORS":            "",
		"COAGENT_BLOCK_E_STATUS":            "",
	}, Values{
		Inputs: map[string]string{"task": hostile},
		Blocks: map[string]Output{
			"Run my-tests": {
				State:      controllerapi.BlockDone,
				Text:       "o\x00k" + hostile,
				Errors:     "warning",
				ExitStatus: &status,
			},
			"B": {State: controllerapi.BlockSkipped},
			"D": {State: controllerapi.BlockDone, Text: "beside, not before"},
		},
	}.Environment(definition, "C"), "only blocks that can run before are visible, each value byte for byte")
}
