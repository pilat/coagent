package pipeline

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

type countedProblem struct {
	calls *int
}

func TestValidate_ReviewDocumentBoundsProblems(t *testing.T) {
	t.Parallel()
	definition := pipelinetest.Connected("A", ">A")
	connection := controllerapi.Connection{
		From: strings.Repeat("a", 65000), To: "A",
		Test: &controllerapi.ConnectionTest{
			Value: strings.Repeat("{{a}}", 13000), Operator: controllerapi.TestIs, Against: "done",
		},
	}
	definition.Connections = append(definition.Connections, connection)
	probe := &validator{}
	probe.reportConnection(connection, "An invalid endpoint.")
	require.LessOrEqual(t, problemBytes(probe.problems), 3*(2000+3))

	problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)
	require.Len(t, problems, 2)
	assert.LessOrEqual(t, problemBytes(problems), 2*3*(2000+3))
}

func TestValidate_ManyBadBlocksBoundsProblems(t *testing.T) {
	t.Parallel()
	definition := controllerapi.Pipeline{Name: "Many problems"}
	for range 10000 {
		definition.Blocks = append(definition.Blocks, controllerapi.Block{
			Name: strings.Repeat("a", 100), Kind: controllerapi.BlockKind(strings.Repeat("b", 200)),
		})
	}
	problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)
	require.Len(t, problems, 100)
	assert.LessOrEqual(t, problemBytes(problems), 100*3*(2000+3))
	assert.Equal(t, controllerapi.PipelineProblem{
		Text: "There are more problems; fix these and save the pipeline again.",
	}, problems[99])
}

func TestProblems_OverflowDoesNotFormatAnotherProblem(t *testing.T) {
	t.Parallel()
	v := &validator{}
	for i := range 100 {
		v.report("A", "Problem %d.", i)
	}
	require.Len(t, v.problems, 100)
	assert.Equal(t, "Problem 99.", v.problems[99].Text)
	calls := 0
	v.report("A", "%s", countedProblem{calls: &calls})
	assert.Zero(t, calls)
	require.Len(t, v.problems, 100)
	assert.Equal(t, controllerapi.PipelineProblem{
		Text: "There are more problems; fix these and save the pipeline again.",
	}, v.problems[99])
}

func (p countedProblem) String() string {
	(*p.calls)++
	return "Another problem."
}

func problemBytes(problems []controllerapi.PipelineProblem) int {
	total := 0
	for _, problem := range problems {
		total += len(problem.Block) + len(problem.ConnectionTo) + len(problem.Text)
	}
	return total
}
