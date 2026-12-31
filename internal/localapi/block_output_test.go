package localapi

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

func (*pipelineStub) BlockOutput(_ context.Context, id int64, maxBytes int) (controllerapi.BlockOutput, error) {
	return controllerapi.BlockOutput{Content: []byte("tail")[:min(4, maxBytes)], OmittedBytes: id}, nil
}

func TestGetBlockOutput_BoundsTheRead(t *testing.T) {
	t.Parallel()
	client := pipelineClient(t, &pipelineStub{})
	response, err := client.GetBlockOutput(t.Context(), &coagentv1.GetBlockOutputRequest{ExecutionId: 7, MaxBytes: 2})
	require.NoError(t, err)
	assert.Equal(t, "ta", string(response.GetOutput()))
	assert.Equal(t, int64(7), response.GetOmittedBytes())

	for _, size := range []int32{0, maxBlockOutputBytes + 1} {
		_, err = client.GetBlockOutput(t.Context(), &coagentv1.GetBlockOutputRequest{ExecutionId: 7, MaxBytes: size})
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	}
}

func TestGetBlockOutput_AppReadsOnlyItsProjects(t *testing.T) {
	t.Parallel()
	authority := newPipelineAuthority(t, true)
	inside := startAPIRun(t, authority.operator, authority.first.GetId(), "inside")
	outside := startAPIRun(t, authority.operator, authority.second.GetId(), "outside")
	first, err := authority.operator.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: inside})
	require.NoError(t, err)
	second, err := authority.operator.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: outside})
	require.NoError(t, err)
	require.Len(t, first.GetExecutions(), 1)
	require.Len(t, second.GetExecutions(), 1)
	request := &coagentv1.GetBlockOutputRequest{ExecutionId: first.GetExecutions()[0].GetId(), MaxBytes: 10}
	_, err = authority.operator.GetBlockOutput(t.Context(), request)
	require.NoError(t, err)
	_, err = authority.app.GetBlockOutput(t.Context(), request)
	require.NoError(t, err)
	var messages []string
	for _, id := range []int64{second.GetExecutions()[0].GetId(), 999} {
		_, err := authority.app.GetBlockOutput(t.Context(), &coagentv1.GetBlockOutputRequest{
			ExecutionId: id, MaxBytes: 10,
		})
		require.Error(t, err)
		assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
		messages = append(messages, refusalMessage(t, err))
	}
	assert.Equal(t, messages[0], messages[1])
}
