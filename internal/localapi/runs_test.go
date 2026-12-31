package localapi

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/controllerapi"
)

func TestPipelineService_RunsAndRefusals(t *testing.T) {
	t.Parallel()
	stub, started := failedRunStub()
	client := pipelineClient(t, stub)
	assertRunStartAndFilter(t, stub, client)
	assertRunDetails(t, client, started)
	assertRunRefusals(t, client)
}

func (s *pipelineStub) StartRun(_ context.Context, start controllerapi.RunStart) (int64, error) {
	s.start = start
	return 812, nil
}

func (s *pipelineStub) Run(_ context.Context, id int64) (controllerapi.RunDetails, error) {
	if id != s.details.Run.ID {
		return controllerapi.RunDetails{}, errors.New("run not found")
	}
	return s.details, nil
}

func (s *pipelineStub) ListRuns(
	_ context.Context, query controllerapi.RunQuery,
) ([]controllerapi.Run, bool, error) {
	s.query = query
	return nil, false, nil
}

func failedRunStub() (*pipelineStub, time.Time) {
	status := 1
	started := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	definition := fullPipeline()
	definition.LastRun = &controllerapi.RunSummary{ID: 812, State: controllerapi.RunFailed, StartedAt: started}
	stub := &pipelineStub{details: controllerapi.RunDetails{
		Run: controllerapi.Run{
			ID: 812, PipelineID: 3, PipelineName: "Repair", State: controllerapi.RunFailed, Image: "team/first:stable",
			StartedBy: "app:bot", StartedAt: started, EndedAt: &started,
		},
		Pipeline: definition, Inputs: map[string]string{"task": "x"},
		Executions: []controllerapi.BlockExecution{
			{
				ID:         1,
				Block:      "Lint",
				State:      controllerapi.BlockFailed,
				ExitStatus: &status,
				Attempt:    1,
				Held:       []string{"Fix"},
				Earlier:    true,
			},
			{ID: 2, Block: "Lint", State: controllerapi.BlockFailed, Attempt: 2, DeadEnd: true, StartedAt: started},
		},
	}}
	return stub, started
}

func assertRunStartAndFilter(t *testing.T, stub *pipelineStub, client coagentv1connect.PipelineServiceClient) {
	t.Helper()
	run, err := client.StartRun(t.Context(), &coagentv1.StartRunRequest{
		PipelineId: 3, Inputs: map[string]string{"task": "x"}, IdempotencyKey: "k",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(812), run.GetRunId())
	assert.Equal(
		t,
		controllerapi.RunStart{PipelineID: 3, Inputs: map[string]string{"task": "x"}, IdempotencyKey: "k"},
		stub.start,
	)

	_, err = client.ListRuns(t.Context(), &coagentv1.ListRunsRequest{
		WorkDir: "/work", PipelineId: 3, Limit: 5, BeforeId: 9, State: coagentv1.RunState_RUN_STATE_FAILED,
	})
	require.NoError(t, err)
	assert.Equal(t, controllerapi.RunQuery{
		WorkDirs: []string{"/work"}, PipelineID: 3, Limit: 5, BeforeID: 9, State: controllerapi.RunFailed,
	}, stub.query)
}

func assertRunDetails(t *testing.T, client coagentv1connect.PipelineServiceClient, started time.Time) {
	t.Helper()
	details, err := client.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: 812})
	require.NoError(t, err)
	assert.Equal(t, coagentv1.RunState_RUN_STATE_FAILED, details.GetRun().GetState())
	assert.Equal(t, coagentv1.RunStarter_RUN_STARTER_APP, details.GetRun().GetStartedBy())
	assert.Equal(t, "team/first:stable", details.GetRun().GetImage())
	assert.Equal(t, started, details.GetRun().GetEndedAt().AsTime())
	assert.Equal(t, "x", details.GetInputs()["task"])
	assert.Equal(t, int64(812), details.GetPipeline().GetLastRun().GetId())
	assert.Equal(t, coagentv1.RunState_RUN_STATE_FAILED, details.GetPipeline().GetLastRun().GetState())
	assert.Nil(t, details.GetPipeline().GetLastRun().GetEndedAt())
	require.Len(t, details.GetExecutions(), 2)
	assert.Equal(t, int32(1), details.GetExecutions()[0].GetExitStatus())
	assert.Equal(t, []string{"Fix"}, details.GetExecutions()[0].GetHeld())
	assert.True(t, details.GetExecutions()[0].GetEarlier())
	assert.Nil(t, details.GetExecutions()[1].ExitStatus)
	assert.True(t, details.GetExecutions()[1].GetDeadEnd())
	assert.Nil(t, details.GetExecutions()[1].GetEndedAt())
}

func assertRunRefusals(t *testing.T, client coagentv1connect.PipelineServiceClient) {
	t.Helper()
	for name, call := range map[string]func() error{
		"key": func() error {
			_, err := client.StartRun(t.Context(), &coagentv1.StartRunRequest{PipelineId: 3})
			return err
		},
		"limit": func() error {
			_, err := client.ListRuns(t.Context(), &coagentv1.ListRunsRequest{Limit: 101})
			return err
		},
		"document": func() error {
			_, err := client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{WorkDir: "/work"})
			return err
		},
	} {
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(call()), name)
	}
	_, err := client.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: 1})
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
}
