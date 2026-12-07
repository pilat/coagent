package schedule

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/tool"
)

var _ Service = (*svc)(nil)

type Service interface {
	Render(ctx context.Context, sessionID int64) (string, error)
	SleepTool(sessionID int64) tool.Tool
	WaitGuard(sessionID int64) *WaitGuard
	ListSchedules(ctx context.Context, sessionID int64) ([]Entry, error)
	PendingSleeps(ctx context.Context, sessionID int64) ([]PendingSleep, error)
	RemoveSchedule(ctx context.Context, sessionID int64, scheduleID int64) error
	// AddSleep records a one-shot wake that resolves one exact suspended tool
	// call. A sleep without callID cannot be resumed honestly and is rejected.
	AddSleep(
		ctx context.Context,
		sessionID int64,
		callID string,
		wakeAt time.Time,
		result string,
	) (Created, error)
	AddRecurring(
		ctx context.Context,
		sessionID int64,
		cronExpr string,
		inputMessage string,
		fresh bool,
	) (Created, error)
	CancelPendingSleeps(ctx context.Context, sessionID int64) (int64, error)
	RemoveAllForSession(ctx context.Context, sessionID int64) error
}

type svc struct {
	store    Store
	sessions *sessionstore.Store
}

func NewService(store Store, sessions *sessionstore.Store) Service {
	return &svc{store: store, sessions: sessions}
}

// SleepTool rejects competing timers while a background producer owns the wake.
func (s *svc) SleepTool(sessionID int64) tool.Tool {
	return NewGuardedSleepTool(s, sessionID, s.sessions)
}

func (s *svc) WaitGuard(sessionID int64) *WaitGuard {
	return &WaitGuard{sessions: s.sessions, sessionID: sessionID}
}

func (s *svc) ListSchedules(ctx context.Context, sessionID int64) ([]Entry, error) {
	schedules, err := s.store.ListSchedules(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list schedules: %w", err)
	}

	result := make([]Entry, len(schedules))

	for i, sc := range schedules {
		result[i] = sc
	}

	return result, nil
}

func (s *svc) PendingSleeps(ctx context.Context, sessionID int64) ([]PendingSleep, error) {
	schedules, err := s.store.ListSchedules(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list pending sleeps: %w", err)
	}

	var pending []PendingSleep

	for _, sched := range schedules {
		if sched.oneShotAt != nil && sched.metadata.ToolCallID != "" {
			valid, err := s.store.CallPending(ctx, sessionID, sched.metadata.ToolCallID)
			if err != nil {
				return nil, fmt.Errorf("check pending sleep: %w", err)
			}

			if !valid {
				// A concurrent reader, stop or the due timer may have retired this row first.
				err := s.store.RemoveSchedule(ctx, sched.id)
				if err != nil && !errors.Is(err, errScheduleNotFound) {
					return nil, fmt.Errorf("pending sleeps: %w", err)
				}

				continue
			}

			pending = append(pending, PendingSleep{
				CallID: sched.metadata.ToolCallID,
				WakeAt: *sched.oneShotAt,
			})
		}
	}

	return pending, nil
}

func (s *svc) RemoveSchedule(ctx context.Context, sessionID, scheduleID int64) error {
	if err := s.store.RemoveScheduleForSession(ctx, sessionID, scheduleID); err != nil {
		return fmt.Errorf("remove schedule: %w", err)
	}

	return nil
}

func (s *svc) CancelPendingSleeps(ctx context.Context, sessionID int64) (int64, error) {
	n, err := s.store.RemoveSleepSchedules(ctx, sessionID)
	if err != nil {
		return 0, fmt.Errorf("cancel pending sleeps: %w", err)
	}

	return n, nil
}

func (s *svc) RemoveAllForSession(ctx context.Context, sessionID int64) error {
	if err := s.store.RemoveAllSchedules(ctx, sessionID); err != nil {
		return fmt.Errorf("remove all schedules: %w", err)
	}

	return nil
}

func (s *svc) AddRecurring(
	ctx context.Context,
	sessionID int64,
	cronExpr, inputMessage string,
	fresh bool,
) (Created, error) {
	if cronExpr == "" {
		return Created{}, errors.New("add recurring schedule: cron expression is required")
	}

	sched, err := s.store.AddSchedule(
		ctx,
		sessionID,
		cronExpr,
		nil,
		inputMessage,
		fresh,
		ScheduleMetadata{},
	)
	if err != nil {
		return Created{}, fmt.Errorf("add recurring schedule: %w", err)
	}

	return describeRecurring(sched, cronExpr), nil
}

func (s *svc) AddSleep(
	ctx context.Context,
	sessionID int64,
	callID string,
	wakeAt time.Time,
	result string,
) (Created, error) {
	if callID == "" {
		return Created{}, errors.New("add sleep: tool call id is required")
	}

	sched, err := s.store.AddSchedule(ctx, sessionID, "", &wakeAt, result, false, ScheduleMetadata{ToolCallID: callID})
	if err != nil {
		return Created{}, fmt.Errorf("add sleep: %w", err)
	}

	return describeSleep(sched, wakeAt), nil
}

func describeRecurring(sched *Schedule, cronExpr string) Created {
	created := Created{ID: sched.id, Type: "cron"}
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

	if schedule, err := parser.Parse(cronExpr); err == nil {
		created.NextFire = schedule.Next(time.Now()).UTC()
	}

	return created
}

func describeSleep(sched *Schedule, wakeAt time.Time) Created {
	return Created{ID: sched.id, Type: "interval", NextFire: wakeAt.UTC()}
}
