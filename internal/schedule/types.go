package schedule

import "time"

// PendingSleep is the domain projection of a one-shot row that owns an exact
// suspended sleep tool call. Generic one-shot schedules are future inputs and
// intentionally do not appear in this view.
type PendingSleep struct {
	CallID string
	WakeAt time.Time
}
