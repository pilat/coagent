package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestValidate_UndeclaredConnectionsStayOutsideTheGraph(t *testing.T) {
	t.Parallel()
	definition := undeclaredChain(t)
	problems := validatePromptly(t, definition)

	require.Len(t, problems, 100)
	for _, problem := range problems[:99] {
		assert.Contains(t, problem.Text, "which is no block")
	}
	assert.Equal(t, controllerapi.PipelineProblem{
		Text: "There are more problems; fix these and save the pipeline again.",
	}, problems[99])
	assert.Contains(t, problems, controllerapi.PipelineProblem{
		ConnectionTo: "U0", Text: `A connection leads to "U0", which is no block.`,
	})
}

func TestValidate_UndeclaredConnectionsSupplyNoReferences(t *testing.T) {
	t.Parallel()
	definition := pipelinetest.Connected("AB", ">A", "A>Gone", "Gone>B", "B>A/1")
	definition.Blocks[1].AI.Message = "{{Gone}}"
	definition.Connections[3].Test = &controllerapi.ConnectionTest{
		Value: "{{Gone}}", Operator: controllerapi.TestIs, Against: "done",
	}
	problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)

	assert.Contains(t, problems, controllerapi.PipelineProblem{
		Block: "B", Text: `The message names "Gone", which is no block that can run before.`,
	})
	assert.Contains(t, problems, controllerapi.PipelineProblem{
		Block: "B", ConnectionTo: "A", Text: `The test after B names "Gone", which is no block that can run before.`,
	})
}

func TestDeclaredGraph_KeepsOnlyDeclaredEndsAndOneConnectionPerPair(t *testing.T) {
	t.Parallel()
	definition := pipelinetest.Connected("AB", ">A", ">A", "A>B", "A!B", "A>Gone", "Gone>B", "B>")
	graph := declaredGraph(definition)

	assert.Equal(t, definition.Blocks, graph.Blocks)
	assert.Equal(t, []controllerapi.Connection{definition.Connections[0], definition.Connections[2]}, graph.Connections)
	assert.Len(t, definition.Connections, 7)
}

func undeclaredChain(t *testing.T) controllerapi.Pipeline {
	t.Helper()
	definition := pipelinetest.Connected("A", ">A", ">U0")
	document, err := json.Marshal(definition)
	require.NoError(t, err)
	size := len(document)

	for i := 0; ; i++ {
		connection := controllerapi.Connection{From: fmt.Sprintf("U%d", i), To: fmt.Sprintf("U%d", i+1)}
		encoded, err := json.Marshal(connection)
		require.NoError(t, err)
		if size+len(encoded)+1 > 128*1024 {
			break
		}

		definition.Connections = append(definition.Connections, connection)
		size += len(encoded) + 1
	}

	document, err = json.Marshal(definition)
	require.NoError(t, err)
	require.LessOrEqual(t, len(document), 128*1024)
	require.Greater(t, len(definition.Connections), 3000)
	return definition
}

func validatePromptly(t *testing.T, definition controllerapi.Pipeline) []controllerapi.PipelineProblem {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	result := make(chan []controllerapi.PipelineProblem, 1)
	go func() { result <- Validate(definition, anyModel, config.CheckBoxImage, anyModel) }()

	select {
	case problems := <-result:
		return problems
	case <-ctx.Done():
		t.Fatal("validation did not finish within ten seconds")
		return nil
	}
}
