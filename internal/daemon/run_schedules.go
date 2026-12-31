package daemon

import (
	"context"
	"errors"
	"time"
)

// StartDueRuns starts the current minute's scheduled runs unless the service is ending.
// Errors from one pipeline do not keep another pipeline's schedules from firing.
func (s *Service) StartDueRuns(ctx context.Context, now time.Time) error {
	schedules, failed := s.pipelines.DueSchedules(ctx, now)
	for _, due := range schedules {
		if s.serviceEnding() {
			break
		}

		progress, err := s.pipelines.Fire(ctx, due)
		failed = errors.Join(failed, err)

		s.startCommands(ctx, progress)
	}

	return failed
}
