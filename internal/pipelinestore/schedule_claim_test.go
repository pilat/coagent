package pipelinestore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFire_ASaveAfterListingInvalidatesTheClaim(t *testing.T) {
	for _, change := range []string{"zone", "pause", "unpause"} {
		t.Run(change, func(t *testing.T) {
			t.Parallel()
			f, saved := scheduledFixture(t, "* * * * *")
			due, err := f.store.DueSchedules(t.Context(), scheduleMinute())
			require.NoError(t, err)
			require.Len(t, due, 1)
			f.store.now = func() time.Time { return scheduleMinute().Add(20 * time.Second) }
			if change == "zone" {
				saved.Schedules[0].TimeZone = "Asia/Tokyo"
			} else {
				saved.Schedules[0].Paused = true
			}
			saved = f.save(saved)
			if change == "unpause" {
				saved.Schedules[0].Paused = false
				f.save(saved)
			}
			before := scheduleRows(t, f)
			progress, err := f.store.Fire(t.Context(), due[0])
			require.NoError(t, err)
			assert.Zero(t, progress)
			assert.Equal(t, before, scheduleRows(t, f))
			assert.Zero(t, f.count(`SELECT COUNT(*) FROM runs`))
		})
	}
}

func TestFire_AFailedStartRollsBackItsClaim(t *testing.T) {
	t.Parallel()
	f, _ := scheduledFixture(t, "* * * * *")
	due, err := f.store.DueSchedules(t.Context(), scheduleMinute())
	require.NoError(t, err)
	require.Len(t, due, 1)
	before := scheduleRows(t, f)
	settle := f.store.settle
	f.store.settle = func(string, string) (string, string, error) {
		return "", "", assert.AnError
	}
	progress, err := f.store.Fire(t.Context(), due[0])
	require.ErrorIs(t, err, assert.AnError)
	assert.Zero(t, progress)
	assert.Equal(t, before, scheduleRows(t, f))
	assert.Zero(t, f.count(`SELECT COUNT(*) FROM runs`))
	assert.Zero(t, f.count(`SELECT COUNT(*) FROM sessions`))
	f.store.settle = settle
	progress, err = f.store.Fire(t.Context(), due[0])
	require.NoError(t, err)
	assert.NotZero(t, progress.RunID)
}
