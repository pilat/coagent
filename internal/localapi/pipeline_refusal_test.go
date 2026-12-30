package localapi

import (
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/pilat/coagent/api/coagent/v1"
)

func TestPipelineService_StaleRevisionIsAborted(t *testing.T) {
	t.Parallel()
	_, _, client, workDir := newPipelineAPI(t, true)
	first := saveAPIPipeline(t, client, workDir)
	next := proto.Clone(first).(*coagentv1.Pipeline)
	next.Blocks[0].Ai.Message = "first tab"
	_, err := client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{WorkDir: workDir, Pipeline: next})
	require.NoError(t, err)
	first.Blocks[0].Ai.Message = "second tab"
	_, err = client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{WorkDir: workDir, Pipeline: first})
	require.Error(t, err)
	assert.Equal(t, connect.CodeAborted, connect.CodeOf(err))
	assert.Equal(
		t,
		"the pipeline was changed after you opened it; load it again and repeat your change",
		refusalMessage(t, err),
	)
}

func TestPipelineService_MissingPipelineHasOnlyItsPublicReason(t *testing.T) {
	t.Parallel()
	_, _, client, _ := newPipelineAPI(t, false)
	_, err := client.RemovePipeline(t.Context(), &coagentv1.RemovePipelineRequest{PipelineId: 123})
	require.Error(t, err)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	assert.Equal(t, "this pipeline does not exist", refusalMessage(t, err))
}

func TestPipelineService_UnregisteredProjectHasOnlyItsPublicReason(t *testing.T) {
	t.Parallel()
	_, _, client, workDir := newPipelineAPI(t, false)
	_, err := client.SavePipeline(
		t.Context(),
		&coagentv1.SavePipelineRequest{WorkDir: workDir, Pipeline: pipelineRow(fullPipeline())},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	assert.Equal(t, "no project at this folder", refusalMessage(t, err))
}
