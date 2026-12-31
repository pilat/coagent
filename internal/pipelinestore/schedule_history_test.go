package pipelinestore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScheduleHistory_NextAtDoesNotAnnounceAUsedMinute(t *testing.T) {
	t.Parallel()
	f, saved := scheduledFixture(t, "* * * * *")
	now := scheduleMinute()
	fired := f.fire(now)
	require.Len(t, fired, 1)
	f.store.now = func() time.Time { return now.Add(-time.Hour) }
	listed, err := f.store.Pipeline(t.Context(), saved.ID)
	require.NoError(t, err)
	require.NotNil(t, listed.Schedules[0].NextAt)
	assert.Equal(t, now.Add(-59*time.Minute), *listed.Schedules[0].NextAt)
	assert.Empty(t, f.fire(*listed.Schedules[0].NextAt), "a backward clock still starts nothing twice")
}

func TestScheduleHistory_ASaveSkipsItsOwnMinute(t *testing.T) {
	t.Parallel()
	f, saved := scheduledFixture(t, "* * * * *")
	now := scheduleMinute()
	f.store.now = func() time.Time { return now.Add(20 * time.Second) }
	saved.Schedules[0].TimeZone = "UTC"
	f.save(saved)
	listed, err := f.store.Pipeline(t.Context(), saved.ID)
	require.NoError(t, err)
	require.NotNil(t, listed.Schedules[0].NextAt)
	assert.Equal(t, now.Add(time.Minute), *listed.Schedules[0].NextAt)
	assert.Empty(t, f.fire(now.Add(30*time.Second)))
}
