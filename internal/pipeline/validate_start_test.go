package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestValidate_AConnectionIntoStartIsAWholePipelineProblem(t *testing.T) {
	t.Parallel()
	problems := Validate(pipelinetest.Connected("A", ">A", "A>"), anyModel, config.CheckBoxImage, anyModel)
	require.Len(t, problems, 1)
	assert.Equal(t, controllerapi.PipelineProblem{
		Text: `A connection from "A" leads into the start of the run.`,
	}, problems[0])
}
