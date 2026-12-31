package localapi

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/controllerapi"
)

type runEnumStub struct {
	pipelineStub
}

func TestPipelineService_CarriesEveryRunState(t *testing.T) {
	for _, test := range []struct {
		word controllerapi.RunState
		wire coagentv1.RunState
	}{
		{word: "", wire: coagentv1.RunState_RUN_STATE_UNSPECIFIED},
		{word: controllerapi.RunRunning, wire: coagentv1.RunState_RUN_STATE_RUNNING},
		{word: controllerapi.RunSucceeded, wire: coagentv1.RunState_RUN_STATE_SUCCEEDED},
		{word: controllerapi.RunFailed, wire: coagentv1.RunState_RUN_STATE_FAILED},
		{word: controllerapi.RunStopped, wire: coagentv1.RunState_RUN_STATE_STOPPED},
	} {
		t.Run(test.wire.String(), func(t *testing.T) {
			t.Parallel()
			stub := &runEnumStub{}
			stub.details = controllerapi.RunDetails{
				Run: controllerapi.Run{ID: 812, State: test.word},
				Pipeline: controllerapi.Pipeline{LastRun: &controllerapi.RunSummary{
					ID: 812, State: test.word,
				}},
			}
			client := runEnumClient(t, stub)
			listed, err := client.ListRuns(t.Context(), &coagentv1.ListRunsRequest{Limit: 1, State: test.wire})
			require.NoError(t, err)
			assert.Equal(t, test.word, stub.query.State, "the sent state becomes the backend filter")
			require.Len(t, listed.GetRuns(), 1)
			assert.Equal(t, test.wire, listed.GetRuns()[0].GetState())
			details, err := client.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: 812})
			require.NoError(t, err)
			assert.Equal(t, test.wire, details.GetRun().GetState())
			assert.Equal(t, test.wire, details.GetPipeline().GetLastRun().GetState())
		})
	}
}

func TestPipelineService_CarriesEveryBlockState(t *testing.T) {
	for _, test := range []struct {
		word controllerapi.BlockState
		wire coagentv1.BlockState
	}{
		{word: "", wire: coagentv1.BlockState_BLOCK_STATE_UNSPECIFIED},
		{word: controllerapi.BlockRunning, wire: coagentv1.BlockState_BLOCK_STATE_RUNNING},
		{word: controllerapi.BlockDone, wire: coagentv1.BlockState_BLOCK_STATE_DONE},
		{word: controllerapi.BlockFailed, wire: coagentv1.BlockState_BLOCK_STATE_FAILED},
		{word: controllerapi.BlockStopped, wire: coagentv1.BlockState_BLOCK_STATE_STOPPED},
		{word: controllerapi.BlockSkipped, wire: coagentv1.BlockState_BLOCK_STATE_SKIPPED},
	} {
		t.Run(test.wire.String(), func(t *testing.T) {
			t.Parallel()
			execution := controllerapi.BlockExecution{ID: 1, Block: "Check", State: test.word}
			stub := &runEnumStub{}
			stub.details = controllerapi.RunDetails{
				Run:        controllerapi.Run{ID: 812, Executions: []controllerapi.BlockExecution{execution}},
				Executions: []controllerapi.BlockExecution{execution},
			}
			client := runEnumClient(t, stub)
			details, err := client.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: 812})
			require.NoError(t, err)
			require.Len(t, details.GetExecutions(), 1)
			assert.Equal(t, test.wire, details.GetExecutions()[0].GetState())
			require.Len(t, details.GetRun().GetExecutions(), 1)
			assert.Equal(t, test.wire, details.GetRun().GetExecutions()[0].GetState())
			listed, err := client.ListRuns(t.Context(), &coagentv1.ListRunsRequest{Limit: 1})
			require.NoError(t, err)
			require.Len(t, listed.GetRuns(), 1)
			require.Len(t, listed.GetRuns()[0].GetExecutions(), 1)
			assert.Equal(t, test.wire, listed.GetRuns()[0].GetExecutions()[0].GetState())
		})
	}
}

func TestPipelineService_CarriesEveryRunStarter(t *testing.T) {
	for _, test := range []struct {
		word string
		wire coagentv1.RunStarter
	}{
		{word: "", wire: coagentv1.RunStarter_RUN_STARTER_UNSPECIFIED},
		{word: controllerapi.StartedByOperator, wire: coagentv1.RunStarter_RUN_STARTER_OPERATOR},
		{word: controllerapi.StartedByAppPrefix + "client", wire: coagentv1.RunStarter_RUN_STARTER_APP},
		{word: controllerapi.StartedBySchedule, wire: coagentv1.RunStarter_RUN_STARTER_SCHEDULE},
	} {
		t.Run(test.wire.String(), func(t *testing.T) {
			t.Parallel()
			stub := &runEnumStub{}
			stub.details = controllerapi.RunDetails{
				Run: controllerapi.Run{ID: 812, StartedBy: test.word},
			}
			client := runEnumClient(t, stub)
			details, err := client.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: 812})
			require.NoError(t, err)
			assert.Equal(t, test.wire, details.GetRun().GetStartedBy())
			listed, err := client.ListRuns(t.Context(), &coagentv1.ListRunsRequest{Limit: 1})
			require.NoError(t, err)
			require.Len(t, listed.GetRuns(), 1)
			assert.Equal(t, test.wire, listed.GetRuns()[0].GetStartedBy())
		})
	}
}

func (s *runEnumStub) ListRuns(
	_ context.Context, query controllerapi.RunQuery,
) ([]controllerapi.Run, bool, error) {
	s.query = query
	return []controllerapi.Run{s.details.Run}, false, nil
}

func runEnumClient(t *testing.T, stub *runEnumStub) coagentv1connect.PipelineServiceClient {
	t.Helper()
	transport, err := NewInProcess(t.Context(), apiStubFactory{control: stub}).Transport("alpha")
	require.NoError(t, err)
	return coagentv1connect.NewPipelineServiceClient(connect.NewClient(transport))
}
