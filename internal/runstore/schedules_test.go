package runstore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
	"github.com/pilat/coagent/internal/pipelinestore"
)

func scheduleMinute() time.Time {
	return time.Date(2027, time.January, 4, 9, 0, 0, 0, time.UTC)
}

func scheduledFixture(t *testing.T, expression string) (*fixture, controllerapi.Pipeline) {
	t.Helper()
	f := newFixture(t)
	f.store.now = func() time.Time { return scheduleMinute().Add(-time.Minute) }
	definition := pipelinetest.Connected("A", ">A")
	definition.Inputs = []controllerapi.PipelineInput{{Name: "task", Required: true}}
	definition.Schedules = []controllerapi.PipelineSchedule{{
		Cron:   expression,
		Inputs: map[string]string{"task": "scheduled work"},
	}}
	return f, f.save(definition)
}

func (f *fixture) fire(now time.Time) []Progress {
	f.t.Helper()
	due, err := f.store.DueSchedules(f.t.Context(), now)
	require.NoError(f.t, err)
	var fired []Progress
	for _, one := range due {
		progress, err := f.store.Fire(f.t.Context(), one)
		require.NoError(f.t, err)
		if progress.RunID != 0 {
			fired = append(fired, progress)
		}
	}
	return fired
}

func TestFire_StartsOneRunForEachDueMinute(t *testing.T) {
	t.Parallel()
	f, saved := scheduledFixture(t, "* * * * *")
	now := scheduleMinute()
	first := f.fire(now.Add(3 * time.Second))
	require.Len(t, first, 1)
	assert.Equal(t, controllerapi.StartedBySchedule, f.run(first[0].RunID).Run.StartedBy)
	assert.Equal(t, "scheduled work", f.run(first[0].RunID).Inputs["task"])
	assert.Empty(t, f.fire(now.Add(50*time.Second)))
	f.end(first[0].RunID, "A", controllerapi.BlockDone, "")
	f.open()
	assert.Empty(t, f.fire(now.Add(55*time.Second)), "a restart keeps the used minute")
	assert.Len(t, f.fire(now.Add(time.Minute)), 1)
	listed, err := f.store.Pipeline(t.Context(), saved.ID)
	require.NoError(t, err)
	assert.NotZero(t, listed.Schedules[0].LastRunID)
	assert.Empty(t, listed.Schedules[0].Note)
}

func TestFire_TwoPassesThatSawTheMinuteStartOneRun(t *testing.T) {
	t.Parallel()
	f, _ := scheduledFixture(t, "* * * * *")
	now := scheduleMinute()
	first, err := f.store.DueSchedules(t.Context(), now)
	require.NoError(t, err)
	second, err := f.store.DueSchedules(t.Context(), now)
	require.NoError(t, err)
	require.Len(t, first, 1)
	require.Equal(t, first, second)
	ready := make(chan struct{})
	results := make(chan error, 2)
	for _, due := range []pipelinestore.Due{first[0], second[0]} {
		go func() {
			<-ready
			_, err := f.store.Fire(t.Context(), due)
			results <- err
		}()
	}
	close(ready)
	for range 2 {
		require.NoError(t, <-results)
	}
	assert.Equal(t, 1, f.count(`SELECT COUNT(*) FROM runs`))
	assert.Equal(t, 1, f.count(`SELECT COUNT(*) FROM sessions`))
	assert.Equal(t, 1, f.count(`SELECT COUNT(*) FROM session_inbox`))
}

func TestFire_SkipsOnlyWhileItsLastRunWorks(t *testing.T) {
	for _, end := range []controllerapi.BlockState{controllerapi.BlockDone, controllerapi.BlockFailed, controllerapi.BlockStopped} {
		t.Run(string(end), func(t *testing.T) {
			t.Parallel()
			f, saved := scheduledFixture(t, "* * * * *")
			now := scheduleMinute()
			first := f.fire(now)
			require.Len(t, first, 1)
			id := first[0].RunID
			assert.Empty(t, f.fire(now.Add(time.Minute)))
			listed, err := f.store.Pipeline(t.Context(), saved.ID)
			require.NoError(t, err)
			assert.Equal(t, "skipped 4 Jan 09:01 (UTC): run #1 was still running", listed.Schedules[0].Note)
			assert.Equal(t, id, listed.Schedules[0].LastRunID)
			if end == controllerapi.BlockStopped {
				_, err = f.store.StopRun(t.Context(), id)
				require.NoError(t, err)
			} else {
				f.end(id, "A", end, "")
			}
			assert.Empty(t, f.fire(now.Add(time.Minute+10*time.Second)), "skipped minute stays used")
			_, err = f.store.RunAgain(t.Context(), id, "A", 0)
			require.NoError(t, err)
			assert.Empty(t, f.fire(now.Add(2*time.Minute)), "RunAgain holds the schedule again")
			f.end(id, "A", end, "")
			assert.Len(t, f.fire(now.Add(3*time.Minute)), 1)
			listed, err = f.store.Pipeline(t.Context(), saved.ID)
			require.NoError(t, err)
			assert.Empty(t, listed.Schedules[0].Note)
		})
	}
}

func TestFire_SkipNoteUsesTheScheduleDateAndZone(t *testing.T) {
	t.Parallel()
	f, saved := scheduledFixture(t, "* * * * *")
	saved.Schedules[0].TimeZone = "Asia/Tokyo"
	saved = f.save(saved)
	now := scheduleMinute().Add(6 * time.Hour)
	require.Len(t, f.fire(now), 1)
	require.Empty(t, f.fire(now.Add(time.Minute)))
	listed, err := f.store.Pipeline(t.Context(), saved.ID)
	require.NoError(t, err)
	assert.Equal(t, "skipped 5 Jan 00:01 (Asia/Tokyo): run #1 was still running", listed.Schedules[0].Note)
}

func TestFire_AMissedMinuteAndABackwardClockStartNothing(t *testing.T) {
	t.Parallel()
	f, _ := scheduledFixture(t, "0 9 * * *")
	now := scheduleMinute()
	assert.Empty(t, f.fire(now.Add(time.Minute)), "late pass does not catch up")
	fired := f.fire(now.AddDate(0, 0, 1).Add(50 * time.Second))
	require.Len(t, fired, 1)
	f.end(fired[0].RunID, "A", controllerapi.BlockDone, "")
	assert.Empty(t, f.fire(now), "backward clock never repeats an earlier minute")
	assert.Empty(t, f.fire(now.AddDate(0, 0, 1)), "the same minute is still used")
	assert.Len(t, f.fire(now.AddDate(0, 0, 2)), 1)
}

func TestDueSchedules_ABrokenPipelineDoesNotHideAnother(t *testing.T) {
	for _, broken := range []string{"document", "zone"} {
		t.Run(broken, func(t *testing.T) {
			t.Parallel()
			f, saved := scheduledFixture(t, "* * * * *")
			saved.ID = 0
			saved.Name = "Good"
			good := f.save(saved)
			query := `UPDATE pipelines SET definition = '{"schedules":"broken"}' WHERE name = 'Test'`
			if broken == "zone" {
				query = `UPDATE pipelines SET definition = json_set(definition, '$.schedules[0].time_zone', 'Lost/Zone') WHERE name = 'Test'`
			}
			_, err := f.db.ExecContext(t.Context(), query)
			require.NoError(t, err)
			due, err := f.store.DueSchedules(t.Context(), scheduleMinute())
			require.Error(t, err)
			require.Len(t, due, 1)
			assert.Equal(t, good.ID, due[0].PipelineID)
			progress, err := f.store.Fire(t.Context(), due[0])
			require.NoError(t, err)
			assert.NotZero(t, progress.RunID)
		})
	}
}
