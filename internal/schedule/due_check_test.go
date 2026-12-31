package schedule_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/schedule"
)

func TestCheck_RefusesUnsupportedExpressionsAndZones(t *testing.T) {
	for _, tc := range []struct {
		name       string
		expression string
		zone       string
		valid      bool
		problem    string
	}{
		{name: "UTC default", expression: "0 9 * * *", valid: true},
		{name: "IANA zone", expression: "0 9 * * *", zone: "Europe/Berlin", valid: true},
		{name: "leap day", expression: "0 0 29 2 *", valid: true},
		{name: "four fields", expression: "0 9 * *", problem: "expected exactly 5 fields, found 4"},
		{name: "six fields", expression: "0 0 9 * * *", problem: "expected exactly 5 fields, found 6"},
		{name: "descriptor", expression: "@daily", problem: "parser does not accept descriptors"},
		{name: "TZ prefix", expression: "TZ=Europe/Berlin 0 9 * * *", problem: "zone has a field of its own"},
		{name: "CRON_TZ prefix", expression: "CRON_TZ=Europe/Berlin 0 9 * * *", problem: "zone has a field of its own"},
		{name: "TZ prefix with tabs", expression: "TZ=UTC\t*\t*\t*\t*", problem: "zone has a field of its own"},
		{name: "CRON_TZ prefix with tabs", expression: "CRON_TZ=UTC\t*\t*\t*\t*", problem: "zone has a field of its own"},
		{name: "invalid zone", expression: "0 9 * * *", zone: "Lost/Zone"},
		{name: "Local is not IANA", expression: "0 9 * * *", zone: "Local"},
		{name: "never occurs", expression: "0 0 30 2 *"},
		{name: "comma only minute", expression: ", * * * *", problem: "a schedule field must name at least one value"},
		{name: "comma only hour", expression: "* ,, * * *", problem: "a schedule field must name at least one value"},
		{name: "comma only day", expression: "* * ,,, * *", problem: "a schedule field must name at least one value"},
		{name: "comma only month", expression: "* * * , *", problem: "a schedule field must name at least one value"},
		{name: "comma only weekday", expression: "* * * * ,,", problem: "a schedule field must name at least one value"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := schedule.Check(tc.expression, tc.zone)
			if tc.problem != "" {
				assert.ErrorContains(t, err, tc.problem)
				return
			}
			if tc.valid {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}
}
