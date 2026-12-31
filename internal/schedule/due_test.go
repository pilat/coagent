package schedule_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/schedule"
)

func TestDue_KeepsTodaysRuleAcrossAChangeOfTheClock(t *testing.T) {
	t.Parallel()
	zone, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)

	for _, text := range []string{"2027-10-31T00:30:00Z", "2027-10-31T01:30:00Z"} {
		minute := instant(t, text)
		due, err := schedule.Due("30 2 * * *", zone, nil, minute)
		require.NoError(t, err)
		assert.True(t, due, text)
		due, err = schedule.Due("30 2 * * *", zone, &minute, minute.Add(10*time.Second))
		require.NoError(t, err)
		assert.False(t, due, "a session's minute still fires once")
	}

	for minute := instant(t, "2027-03-28T00:00:00Z"); minute.Before(instant(t, "2027-03-28T03:00:00Z")); minute = minute.Add(time.Minute) {
		due, err := schedule.Due("30 2 * * *", zone, nil, minute)
		require.NoError(t, err)
		assert.False(t, due, minute.String())
	}
}

func instant(t *testing.T, text string) time.Time {
	t.Helper()
	result, err := time.Parse(time.RFC3339, text)
	require.NoError(t, err)
	return result
}
