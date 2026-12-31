package pipelinestore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestFire_KeepsTheSessionRuleAcrossAChangeOfTheClock(t *testing.T) {
	for _, test := range []struct {
		name  string
		start time.Time
		next  time.Time
		want  []time.Time
	}{
		{
			name:  "repeated hour",
			start: time.Date(2027, time.October, 31, 0, 0, 0, 0, time.UTC),
			next:  time.Date(2027, time.October, 31, 0, 30, 0, 0, time.UTC),
			want: []time.Time{
				time.Date(2027, time.October, 31, 0, 30, 0, 0, time.UTC),
				time.Date(2027, time.October, 31, 1, 30, 0, 0, time.UTC),
			},
		},
		{
			name:  "skipped hour",
			start: time.Date(2027, time.March, 28, 0, 0, 0, 0, time.UTC),
			next:  time.Date(2027, time.March, 29, 0, 30, 0, 0, time.UTC),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			f, saved := scheduledFixture(t, "30 2 * * *")
			minute := test.start.Add(-time.Minute)
			f.store.now = func() time.Time { return minute }
			saved.Schedules[0].TimeZone = "Europe/Berlin"
			f.save(saved)
			listed, err := f.store.Pipeline(t.Context(), saved.ID)
			require.NoError(t, err)
			require.NotNil(t, listed.Schedules[0].NextAt)
			assert.True(t, test.next.Equal(*listed.Schedules[0].NextAt), "next occurrence")
			var fired []time.Time
			for minute = test.start; minute.Before(test.start.Add(3 * time.Hour)); minute = minute.Add(time.Minute) {
				for _, progress := range f.fire(minute) {
					fired = append(fired, minute)
					f.end(progress.RunID, "A", controllerapi.BlockDone, "")
					if len(fired) < len(test.want) {
						listed, err = f.store.Pipeline(t.Context(), saved.ID)
						require.NoError(t, err)
						require.NotNil(t, listed.Schedules[0].NextAt)
						assert.True(
							t,
							test.want[len(fired)].Equal(*listed.Schedules[0].NextAt),
							"next repeated occurrence",
						)
					}
				}
			}
			assert.Equal(t, test.want, fired)
		})
	}
}
