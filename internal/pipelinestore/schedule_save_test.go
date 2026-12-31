package pipelinestore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestSavePipeline_ASavedScheduleDoesNotFireInItsOwnMinute(t *testing.T) {
	for _, change := range []string{"new", "unpaused", "zone", "inputs"} {
		t.Run(change, func(t *testing.T) {
			t.Parallel()
			f, saved := scheduledFixture(t, "* * * * *")
			now := scheduleMinute()
			if change == "unpaused" {
				saved.Schedules[0].Paused = true
				saved = f.save(saved)
				assert.Empty(t, f.fire(now), "paused schedules start nothing")
				saved.Schedules[0].Paused = false
			}
			f.store.now = func() time.Time { return now.Add(20 * time.Second) }
			switch change {
			case "new":
				saved.Schedules = append(saved.Schedules, controllerapi.PipelineSchedule{
					Cron:   "*/1 * * * *",
					Inputs: map[string]string{"task": "new"},
				})
			case "zone":
				saved.Schedules[0].TimeZone = "Asia/Tokyo"
			case "inputs":
				saved.Schedules[0].Inputs["task"] = "edited input"
			}
			f.save(saved)
			fired := f.fire(now.Add(30 * time.Second))
			if change == "new" || change == "inputs" {
				require.Len(t, fired, 1, "unchanged rule keeps its due minute")
				if change == "inputs" {
					assert.Equal(t, "edited input", f.run(fired[0].RunID).Inputs["task"])
				}
				return
			}
			assert.Empty(t, fired)
			assert.Len(t, f.fire(now.Add(time.Minute)), 1)
		})
	}
}

func TestSavePipeline_ZoneAndPauseKeepTheLastRun(t *testing.T) {
	t.Parallel()
	f, saved := scheduledFixture(t, "* * * * *")
	now := scheduleMinute()
	fired := f.fire(now)
	require.Len(t, fired, 1)
	f.store.now = func() time.Time { return now.Add(time.Minute) }
	saved.Schedules[0].Paused = true
	saved.Schedules[0].TimeZone = "Asia/Tokyo"
	saved = f.save(saved)
	saved.Schedules[0].Paused = false
	saved = f.save(saved)
	assert.Empty(t, f.fire(now.Add(2*time.Minute)), "zone and pause edits remember the working run")
	listed, err := f.store.Pipeline(t.Context(), saved.ID)
	require.NoError(t, err)
	assert.Equal(t, fired[0].RunID, listed.Schedules[0].LastRunID)
}

func TestSavePipeline_ARefusedSaveLeavesScheduleRows(t *testing.T) {
	t.Parallel()
	f, saved := scheduledFixture(t, "* * * * *")
	f.fire(scheduleMinute())
	before := scheduleRows(t, f)
	stale := saved
	saved.Name = "Renamed"
	saved = f.save(saved)
	stale.Schedules = nil
	_, _, err := f.store.SavePipeline(t.Context(), f.project, stale)
	require.ErrorIs(t, err, controllerapi.ErrPipelineChanged)
	assert.Equal(t, before, scheduleRows(t, f))
	other := saved
	other.ID = 0
	other.Name = "Taken"
	other.Schedules = nil
	f.save(other)
	saved.Name = "Taken"
	saved.Schedules = nil
	_, problems, err := f.store.SavePipeline(t.Context(), f.project, saved)
	require.NoError(t, err)
	require.NotEmpty(t, problems)
	assert.Equal(t, before, scheduleRows(t, f))
}

func TestFire_RemovedSchedulesAndPipelinesStartNothing(t *testing.T) {
	for _, removal := range []string{"schedule", "pipeline"} {
		t.Run(removal, func(t *testing.T) {
			t.Parallel()
			f, saved := scheduledFixture(t, "* * * * *")
			due, err := f.store.DueSchedules(t.Context(), scheduleMinute())
			require.NoError(t, err)
			require.Len(t, due, 1)
			if removal == "pipeline" {
				require.NoError(t, f.store.RemovePipeline(t.Context(), saved.ID))
			} else {
				saved.Schedules = nil
				f.save(saved)
			}
			assert.Zero(t, f.count(`SELECT COUNT(*) FROM pipeline_schedules`))
			progress, err := f.store.Fire(t.Context(), due[0])
			require.NoError(t, err)
			assert.Zero(t, progress)
			assert.Empty(t, f.fire(scheduleMinute().Add(time.Minute)))
		})
	}
}

func scheduleRows(t *testing.T, f *fixture) []string {
	t.Helper()
	rows, err := f.db.QueryContext(
		t.Context(),
		`SELECT cron || ':' || last_fired_at || ':' || COALESCE(last_run_id, 0) || ':' || note FROM pipeline_schedules ORDER BY pipeline_id, cron`,
	)
	require.NoError(t, err)
	defer rows.Close()
	var result []string
	for rows.Next() {
		var value string
		require.NoError(t, rows.Scan(&value))
		result = append(result, value)
	}
	require.NoError(t, rows.Err())
	return result
}
