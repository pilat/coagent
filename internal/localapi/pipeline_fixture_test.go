package localapi

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/controllerapi"
)

func (b *apiBackend) SavePipeline(
	ctx context.Context,
	projectID int64,
	definition controllerapi.Pipeline,
) (controllerapi.Pipeline, []controllerapi.PipelineProblem, error) {
	return b.pipelines.SavePipeline(ctx, projectID, definition)
}

func (b *apiBackend) RemovePipeline(ctx context.Context, id int64) error {
	return b.pipelines.RemovePipeline(ctx, id)
}

func saveAPIPipeline(
	t *testing.T,
	client coagentv1connect.PipelineServiceClient,
	workDir string,
) *coagentv1.Pipeline {
	t.Helper()
	definition := pipelineRow(fullPipeline())
	definition.Id, definition.Revision = 0, 0
	response, err := client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
		WorkDir:  workDir,
		Pipeline: definition,
	})
	require.NoError(t, err)
	require.Empty(t, response.GetProblems())
	require.NotNil(t, response.GetPipeline())
	return response.GetPipeline()
}
