package daemon

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/pipelinestore"
)

func TestHarnessScenario_AScheduleStartsOneRunAMinuteAcrossARestart(t *testing.T) {
	probe := newCommandJoinProbe(t)
	commands := make(chan environment.Command, 2)
	first := newHarness(t, harnessOptions{
		runCommand: func(ctx context.Context, command environment.Command, stdout, stderr io.Writer) (int, error) {
			commands <- command
			return probe.run(ctx, command, stdout, stderr)
		},
	})
	t.Cleanup(func() { closeOnce(probe.release) })
	definition := commandOnlyDefinition()
	definition.Inputs = []controllerapi.PipelineInput{{Name: "task", Required: true}}
	definition.Schedules = []controllerapi.PipelineSchedule{{
		Cron:   "* * * * *",
		Inputs: map[string]string{"task": "scheduled text"},
	}}
	saved := first.savePipeline(definition)
	minute := scheduledMinute(t, first, saved.ID)
	require.NoError(t, first.mgr.StartDueRuns(first.ctx, minute))
	waitForScenarioSignal(t, probe.started, "scheduled command")
	command := <-commands
	assert.Equal(t, "scheduled text", command.Environment["COAGENT_INPUT_TASK"])
	assert.Equal(t, "build", command.Script)
	runs := scheduledRuns(t, first)
	require.Len(t, runs, 1)
	assert.Equal(t, controllerapi.StartedBySchedule, runs[0].StartedBy)
	assert.Equal(t, "scheduled text", runs[0].Title)
	require.NoError(t, first.mgr.StartDueRuns(first.ctx, minute.Add(20*time.Second)))
	require.NoError(t, first.mgr.StartDueRuns(first.ctx, minute.Add(time.Minute)))
	require.Len(t, scheduledRuns(t, first), 1)
	listed, err := first.mgr.pipelines.Pipeline(first.ctx, saved.ID)
	require.NoError(t, err)
	assert.Contains(t, listed.Schedules[0].Note, "was still running")
	close(probe.finish)
	closeOnce(probe.release)
	first.waitRun(runs[0].ID, controllerapi.RunSucceeded)
	second := first.restart(nil)
	require.NoError(t, second.mgr.Start(second.ctx))
	require.NoError(t, second.mgr.StartDueRuns(second.ctx, minute.Add(time.Minute+20*time.Second)))
	require.Len(t, scheduledRuns(t, second), 1)
	require.NoError(t, second.mgr.StartDueRuns(second.ctx, minute.Add(2*time.Minute)))
	runs = scheduledRuns(t, second)
	require.Len(t, runs, 2)
	second.waitRun(runs[0].ID, controllerapi.RunSucceeded)
	assert.Equal(t, "scheduled text", (<-commands).Environment["COAGENT_INPUT_TASK"])
}

func TestHarnessScenario_ServiceEndingStartsNoScheduledRun(t *testing.T) {
	for _, during := range []bool{false, true} {
		t.Run(map[bool]string{false: "already ending", true: "between firings"}[during], func(t *testing.T) {
			h := newHarness(t, harnessOptions{})
			ending := make(chan struct{})
			h.mgr.ending = ending
			definition := onlyAsk("scheduled work")
			definition.Name = "First"
			definition.Schedules = []controllerapi.PipelineSchedule{{Cron: "* * * * *"}}
			first := h.savePipeline(definition)
			minute := scheduledMinute(t, h, first.ID)
			definition.Name = "Second"
			second := h.savePipeline(definition)
			scheduledMinute(t, h, second.ID)
			if during {
				h.mgr.pipelines = pipelinestore.NewStore(
					h.db,
					h.store,
					func(model, effort string) (string, string, error) {
						closeOnce(ending)
						return model, effort, nil
					},
				)
			} else {
				close(ending)
			}
			require.NoError(t, h.mgr.StartDueRuns(h.ctx, minute))
			want := 0
			if during {
				want = 1
			}
			assert.Len(t, scheduledRuns(t, h), want)
			var fired int
			require.NoError(t, h.db.QueryRowContext(h.ctx,
				`SELECT COUNT(*) FROM pipeline_schedules WHERE last_fired_at >= ?`, minute).Scan(&fired))
			assert.Equal(t, want, fired, "ending leaves all later occurrences untouched")
		})
	}
}

func TestHarnessScenario_ABrokenScheduleDoesNotStopAnotherPipeline(t *testing.T) {
	for _, broken := range []string{"document", "zone"} {
		t.Run(broken, func(t *testing.T) {
			h := newHarness(t, harnessOptions{
				runCommand: func(context.Context, environment.Command, io.Writer, io.Writer) (int, error) {
					return 0, nil
				},
			})
			definition := commandOnlyDefinition()
			definition.Name = "Broken"
			definition.Schedules = []controllerapi.PipelineSchedule{{Cron: "* * * * *"}}
			saved := h.savePipeline(definition)
			minute := scheduledMinute(t, h, saved.ID)
			if broken == "document" {
				_, err := h.db.ExecContext(h.ctx,
					`UPDATE pipelines SET definition = '{"schedules":"broken"}' WHERE id = ?`, saved.ID)
				require.NoError(t, err)
			} else {
				_, err := h.db.ExecContext(
					h.ctx,
					`UPDATE pipelines SET definition = json_set(definition, '$.schedules[0].time_zone', 'Lost/Zone') WHERE id = ?`,
					saved.ID,
				)
				require.NoError(t, err)
			}
			definition.Name = "Good"
			good := h.savePipeline(definition)
			scheduledMinute(t, h, good.ID)
			require.Error(t, h.mgr.StartDueRuns(h.ctx, minute))
			runs := scheduledRuns(t, h)
			require.Len(t, runs, 1)
			assert.Equal(t, good.ID, runs[0].PipelineID)
			h.waitRun(runs[0].ID, controllerapi.RunSucceeded)
		})
	}
}

func TestSavePipeline_AProblemLeavesSchedulesUntouched(t *testing.T) {
	h := newHarness(t, harnessOptions{})
	definition := commandOnlyDefinition()
	definition.Schedules = []controllerapi.PipelineSchedule{{Cron: "* * * * *"}}
	saved := h.savePipeline(definition)
	scheduledMinute(t, h, saved.ID)
	var before string
	query := `SELECT json_array(cron, last_fired_at, last_run_id, note) FROM pipeline_schedules WHERE pipeline_id = ?`
	require.NoError(t, h.db.QueryRowContext(h.ctx, query, saved.ID).Scan(&before))
	saved.Schedules[0].Paused = true
	saved.Inputs = []controllerapi.PipelineInput{{Name: "required", Required: true}}
	_, problems, err := h.mgr.SavePipeline(h.ctx, h.projectID, saved)
	require.NoError(t, err)
	require.NotEmpty(t, problems)
	var after string
	require.NoError(t, h.db.QueryRowContext(h.ctx, query, saved.ID).Scan(&after))
	assert.Equal(t, before, after)
	listed, err := h.mgr.pipelines.Pipeline(h.ctx, saved.ID)
	require.NoError(t, err)
	assert.Equal(t, saved.Revision, listed.Revision)
	assert.False(t, listed.Schedules[0].Paused)
}

func scheduledMinute(t *testing.T, h *harness, pipelineID int64) time.Time {
	t.Helper()
	minute := time.Date(2027, time.January, 2, 9, 0, 0, 0, time.UTC)
	_, err := h.db.ExecContext(h.ctx,
		`UPDATE pipeline_schedules SET last_fired_at = ? WHERE pipeline_id = ?`, minute.Add(-time.Minute), pipelineID)
	require.NoError(t, err)
	return minute
}

func scheduledRuns(t *testing.T, h *harness) []controllerapi.Run {
	t.Helper()
	runs, _, err := h.mgr.pipelines.Runs(h.ctx, controllerapi.RunQuery{Limit: 10})
	require.NoError(t, err)
	return runs
}
