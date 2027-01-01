package localapi

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/controllerapi"
)

type schedulePipelineStub struct {
	pipelineStub
	returned controllerapi.Pipeline
}

func TestSavePipeline_CarriesSchedulesBothWays(t *testing.T) {
	t.Parallel()
	next := time.Date(2027, time.January, 2, 9, 0, 0, 0, time.UTC)
	want := fullPipeline()
	want.Schedules = []controllerapi.PipelineSchedule{{
		Cron:      "0 9 * * *",
		TimeZone:  "Europe/Berlin",
		Inputs:    map[string]string{"task": "check\n$(example) {{Lint}} /stop"},
		NextAt:    &next,
		LastRunID: 812,
		Note:      "skipped 2 Jan 09:00 (UTC): run #812 was still running",
	}, {
		Cron:   "30 9 * * *",
		Paused: true,
	}}
	stub := &schedulePipelineStub{returned: want}
	transport, err := NewInProcess(t.Context(), apiStubFactory{control: stub}).Transport("alpha")
	require.NoError(t, err)
	client := coagentv1connect.NewPipelineServiceClient(connect.NewClient(transport))
	response, err := client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
		WorkDir:  "/work",
		Pipeline: pipelineRow(want),
	})
	require.NoError(t, err)
	require.Len(t, stub.saved.Schedules, 2)
	sent := want.Schedules[0]
	sent.NextAt = nil
	sent.LastRunID = 0
	sent.Note = ""
	assert.Equal(t, sent, stub.saved.Schedules[0], "server metadata sent by a client is ignored")
	assert.Equal(t, want.Schedules[1], stub.saved.Schedules[1])
	require.Len(t, response.GetPipeline().GetSchedules(), 2)
	assert.True(t, proto.Equal(&coagentv1.PipelineSchedule{
		Cron:      want.Schedules[0].Cron,
		TimeZone:  want.Schedules[0].TimeZone,
		Inputs:    want.Schedules[0].Inputs,
		NextAt:    timestamppb.New(next),
		LastRunId: 812,
		Note:      want.Schedules[0].Note,
	}, response.GetPipeline().GetSchedules()[0]))
	assert.True(t, response.GetPipeline().GetSchedules()[1].GetPaused())
	assert.Nil(t, response.GetPipeline().GetSchedules()[1].GetNextAt())
}

func TestSavePipeline_ReturnsScheduleHistory(t *testing.T) {
	t.Parallel()
	_, _, client, workDir := newPipelineAPI(t, true)
	definition := pipelineRow(fullPipeline())
	definition.Id = 0
	definition.Revision = 0
	definition.Schedules = []*coagentv1.PipelineSchedule{{
		Cron:   "* * * * *",
		Inputs: map[string]string{"task": "scheduled work"},
	}}
	response, err := client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
		WorkDir:  workDir,
		Pipeline: definition,
	})
	require.NoError(t, err)
	require.Empty(t, response.GetProblems())
	require.Len(t, response.GetPipeline().GetSchedules(), 1)
	wanted := response.GetPipeline().GetSchedules()[0]
	require.NotNil(t, wanted.GetNextAt())
	assert.True(t, wanted.GetNextAt().AsTime().After(response.GetPipeline().GetUpdatedAt().AsTime()))
	assert.Zero(t, wanted.GetLastRunId())
	assert.Empty(t, wanted.GetNote())
}

func TestSavePipeline_AnAbsentScheduleListIsStoredAsAnArray(t *testing.T) {
	t.Parallel()
	f, _, client, workDir := newPipelineAPI(t, true)
	saved := saveAPIPipeline(t, client, workDir)
	var kind string
	err := f.db.QueryRowContext(t.Context(),
		`SELECT json_type(definition, '$.schedules') FROM pipelines WHERE id = ?`, saved.GetId()).Scan(&kind)
	require.NoError(t, err)
	assert.Equal(t, "array", kind)
}

func TestPipelineService_OperatorAndAppReadScheduledRuns(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	workDir := t.TempDir()
	_, err := f.store.GetOrCreateProject(t.Context(), workDir)
	require.NoError(t, err)
	f.entries[1].Control = f.factory.ForApp("beta", []string{workDir})
	server := f.start(t)
	operator := coagentv1connect.NewPipelineServiceClient(server.client(t, "Bearer "+f.tokens["alpha"]))
	app := coagentv1connect.NewPipelineServiceClient(server.client(t, "Bearer "+f.tokens["beta"]))
	definition := pipelineRow(fullPipeline())
	definition.Id = 0
	definition.Revision = 0
	definition.Schedules = []*coagentv1.PipelineSchedule{{
		Cron:     "* * * * *",
		TimeZone: "Europe/Berlin",
		Inputs:   map[string]string{"task": "scheduled\n$(example) /stop"},
	}}
	saved, err := operator.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
		WorkDir:  workDir,
		Pipeline: definition,
	})
	require.NoError(t, err)
	require.Empty(t, saved.GetProblems())
	require.Len(t, saved.GetPipeline().GetSchedules(), 1)
	assert.NotNil(t, saved.GetPipeline().GetSchedules()[0].GetNextAt())
	minute := time.Now().UTC().Truncate(time.Minute).Add(10 * time.Minute)
	due, err := f.backend.pipelines.DueSchedules(t.Context(), minute)
	require.NoError(t, err)
	require.Len(t, due, 1)
	started, err := f.backend.pipelines.Fire(t.Context(), due[0])
	require.NoError(t, err)
	require.NotZero(t, started.RunID)
	due, err = f.backend.pipelines.DueSchedules(t.Context(), minute.Add(time.Minute))
	require.NoError(t, err)
	require.Len(t, due, 1)
	_, err = f.backend.pipelines.Fire(t.Context(), due[0])
	require.NoError(t, err)
	for name, client := range map[string]coagentv1connect.PipelineServiceClient{"operator": operator, "app": app} {
		t.Run(name, func(t *testing.T) {
			listed, err := client.ListPipelines(t.Context(), &coagentv1.ListPipelinesRequest{WorkDir: workDir})
			require.NoError(t, err)
			require.Len(t, listed.GetPipelines(), 1)
			require.Len(t, listed.GetPipelines()[0].GetSchedules(), 1)
			read := listed.GetPipelines()[0].GetSchedules()[0]
			assert.Equal(t, definition.GetSchedules()[0].GetCron(), read.GetCron())
			assert.Equal(t, definition.GetSchedules()[0].GetTimeZone(), read.GetTimeZone())
			assert.Equal(t, definition.GetSchedules()[0].GetInputs(), read.GetInputs())
			assert.False(t, read.GetPaused())
			assert.NotNil(t, read.GetNextAt())
			assert.Equal(t, started.RunID, read.GetLastRunId())
			assert.Contains(t, read.GetNote(), "was still running")
			run, err := client.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: started.RunID})
			require.NoError(t, err)
			assert.Equal(t, coagentv1.RunStarter_RUN_STARTER_SCHEDULE, run.GetRun().GetStartedBy())
			assert.Equal(t, definition.GetSchedules()[0].GetInputs(), run.GetInputs())
			runs, err := client.ListRuns(t.Context(), &coagentv1.ListRunsRequest{WorkDir: workDir, Limit: 10})
			require.NoError(t, err)
			require.Len(t, runs.GetRuns(), 1)
			assert.Equal(t, coagentv1.RunStarter_RUN_STARTER_SCHEDULE, runs.GetRuns()[0].GetStartedBy())
		})
	}
	_, err = app.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{WorkDir: workDir, Pipeline: definition})
	require.Error(t, err)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	assert.Equal(t, "an app cannot change pipelines", refusalMessage(t, err))
}

func (s *schedulePipelineStub) SavePipeline(
	_ context.Context, workDir string, definition controllerapi.Pipeline,
) (controllerapi.Pipeline, []controllerapi.PipelineProblem, error) {
	definition.WorkDir = workDir
	s.saved = definition
	return s.returned, nil, nil
}
