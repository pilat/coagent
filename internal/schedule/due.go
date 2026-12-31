package schedule

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

var dueParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// Due applies the same per-minute cron rule to session and pipeline schedules.
func Due(expression string, zone *time.Location, lastFired *time.Time, now time.Time) (bool, error) {
	minute := now.Truncate(time.Minute)

	next, err := Next(expression, zone, minute.Add(-time.Minute))
	if err != nil {
		return false, err
	}

	return next.Equal(minute) && (lastFired == nil || !lastFired.Truncate(time.Minute).Equal(minute)), nil
}

// Check accepts pipeline expressions that can occur in their IANA zone; empty means UTC.
func Check(expression, zoneName string) error {
	if strings.Contains(expression, "=") {
		return errors.New("the time zone has a field of its own")
	}

	for field := range strings.FieldsSeq(expression) {
		if strings.Trim(field, ",") == "" {
			return errors.New("a schedule field must name at least one value")
		}
	}

	if zoneName == "Local" {
		return errors.New("the time zone Local is not an IANA name")
	}

	zone, err := time.LoadLocation(zoneName)
	if err != nil {
		return fmt.Errorf("load time zone %q: %w", zoneName, err)
	}

	next, err := Next(expression, zone, time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		return fmt.Errorf("check schedule: %w", err)
	}

	if next.IsZero() {
		return errors.New("the expression never comes due")
	}

	return nil
}

// Next returns the next matching real minute in zone using the shared cron parser.
func Next(expression string, zone *time.Location, after time.Time) (time.Time, error) {
	rule, err := dueParser.Parse(expression)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse schedule: %w", err)
	}

	return rule.Next(after.In(zone)), nil
}
