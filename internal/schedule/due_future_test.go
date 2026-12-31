package schedule_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/schedule"
)

func TestNext_FindsALeapDayYearsAhead(t *testing.T) {
	for _, test := range []struct {
		zone string
		want string
	}{
		{zone: "UTC", want: "2032-02-29T00:00:00Z"},
		{zone: "Europe/Berlin", want: "2032-02-28T23:00:00Z"},
	} {
		t.Run(test.zone, func(t *testing.T) {
			t.Parallel()
			zone, err := time.LoadLocation(test.zone)
			require.NoError(t, err)
			next, err := schedule.Next("0 0 29 2 *", zone, instant(t, "2029-03-01T00:00:00Z"))
			require.NoError(t, err)
			assert.Equal(t, instant(t, test.want), next.UTC())
		})
	}
}
