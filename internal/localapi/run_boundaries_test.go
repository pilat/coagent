package localapi

import (
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
)

func TestPipelineService_RefusesInvalidRunInputs(t *testing.T) {
	for _, test := range []struct {
		name   string
		inputs map[string]string
		reason string
	}{
		{name: "missing required", reason: `the input "task" is required`},
		{name: "blank required", inputs: map[string]string{"task": " \n"}, reason: `the input "task" is required`},
		{
			name: "unknown input", inputs: map[string]string{"task": "check", "extra": "unwanted"},
			reason: `the pipeline has no input "extra"`,
		},
		{
			name: "large input", inputs: map[string]string{"task": strings.Repeat("x", 32*1024+1)},
			reason: "at most 32768 fit",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			authority := newPipelineAuthority(t, false)
			_, err := authority.operator.StartRun(t.Context(), &coagentv1.StartRunRequest{
				PipelineId: authority.first.GetId(), Inputs: test.inputs, IdempotencyKey: "refused",
			})
			require.Error(t, err)
			assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
			message := refusalMessage(t, err)
			assert.Contains(t, message, test.reason)
			assert.Equal(t, 1, strings.Count(message, "start run:"), "the operation is named once: %s", message)
			assertNoAPIRuns(t, authority.operator)
		})
	}
}

func TestPipelineService_RefusesRunInputsOverTheirCombinedLimit(t *testing.T) {
	t.Parallel()
	authority := newPipelineAuthority(t, false)
	definition := authority.first
	inputs := map[string]string{"task": strings.Repeat("x", 32*1024)}
	for _, name := range []string{"second", "third", "fourth", "fifth"} {
		definition.Inputs = append(definition.Inputs, &coagentv1.PipelineInput{Name: name})
		inputs[name] = strings.Repeat("x", 32*1024)
	}
	saved, err := authority.operator.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
		WorkDir: definition.GetWorkDir(), Pipeline: definition,
	})
	require.NoError(t, err)
	require.Empty(t, saved.GetProblems())
	_, err = authority.operator.StartRun(t.Context(), &coagentv1.StartRunRequest{
		PipelineId: definition.GetId(), Inputs: inputs, IdempotencyKey: "too much text",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	assert.Contains(t, refusalMessage(t, err), "the inputs take 163840 bytes; at most 131072 fit")
	assertNoAPIRuns(t, authority.operator)
}

func TestPipelineService_RunAgainRefusesARunningRunWithOneReasonPrefix(t *testing.T) {
	t.Parallel()
	authority := newPipelineAuthority(t, false)
	id := startAPIRun(t, authority.operator, authority.first.GetId(), "working")
	before, err := authority.operator.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: id})
	require.NoError(t, err)
	_, err = authority.operator.RunAgain(t.Context(), &coagentv1.RunAgainRequest{RunId: id, Block: "Lint"})
	require.Error(t, err)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	message := refusalMessage(t, err)
	assert.Contains(t, message, "is still running; stop it first")
	assert.Equal(t, 1, strings.Count(message, "run again:"), "the operation is named once: %s", message)
	after, err := authority.operator.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: id})
	require.NoError(t, err)
	assert.True(t, proto.Equal(before, after), "a refused repeat changes no execution")
}

func TestPipelineService_StopRunRefusalNamesItsOperationOnce(t *testing.T) {
	t.Parallel()
	authority := newPipelineAuthority(t, false)
	_, err := authority.operator.StopRun(t.Context(), &coagentv1.StopRunRequest{RunId: 999})
	require.Error(t, err)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	message := refusalMessage(t, err)
	assert.Contains(t, message, "run 999 not found")
	assert.Equal(t, 1, strings.Count(message, "stop run:"), "the operation is named once: %s", message)
	assertNoAPIRuns(t, authority.operator)
}

func TestPipelineService_RemovedPipelineKeepsItsRunAndStartKey(t *testing.T) {
	t.Parallel()
	authority := newPipelineAuthority(t, false)
	id := startAPIRun(t, authority.operator, authority.first.GetId(), "original")
	before, err := authority.operator.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: id})
	require.NoError(t, err)
	_, err = authority.operator.RemovePipeline(t.Context(), &coagentv1.RemovePipelineRequest{
		PipelineId: authority.first.GetId(),
	})
	require.NoError(t, err)
	_, err = authority.operator.StartRun(t.Context(), &coagentv1.StartRunRequest{
		PipelineId: authority.first.GetId(), Inputs: map[string]string{"task": "check"}, IdempotencyKey: "new",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	assert.Equal(t, "this pipeline does not exist", refusalMessage(t, err))
	assert.Equal(t, id, startAPIRun(t, authority.operator, authority.first.GetId(), "original"))
	after, err := authority.operator.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: id})
	require.NoError(t, err)
	assert.True(t, proto.Equal(before, after), "removal and retry preserve the run's snapshot")
	listed, err := authority.operator.ListRuns(t.Context(), &coagentv1.ListRunsRequest{Limit: 10})
	require.NoError(t, err)
	require.Len(t, listed.GetRuns(), 1)
	assert.Equal(t, id, listed.GetRuns()[0].GetId())
}

func TestPipelineService_ListRunsRefusesANegativeBeforeID(t *testing.T) {
	t.Parallel()
	authority := newPipelineAuthority(t, false)
	id := startAPIRun(t, authority.operator, authority.first.GetId(), "working")
	_, err := authority.operator.ListRuns(t.Context(), &coagentv1.ListRunsRequest{Limit: 10, BeforeId: -1})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.Equal(t, "before_id must not be negative", refusalMessage(t, err))
	listed, err := authority.operator.ListRuns(t.Context(), &coagentv1.ListRunsRequest{Limit: 10})
	require.NoError(t, err)
	require.Len(t, listed.GetRuns(), 1)
	assert.Equal(t, id, listed.GetRuns()[0].GetId(), "zero still starts at the newest run")
}

func assertNoAPIRuns(t *testing.T, client coagentv1connect.PipelineServiceClient) {
	t.Helper()
	listed, err := client.ListRuns(t.Context(), &coagentv1.ListRunsRequest{Limit: 10})
	require.NoError(t, err)
	assert.Empty(t, listed.GetRuns(), "refused inputs start no run")
}
