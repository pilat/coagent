package builtin

import (
	"context"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

type allowSleepWait struct{}

func (allowSleepWait) HasPendingBackgroundWait(_ context.Context, _ int64) (bool, error) {
	return false, nil
}

type mockScheduleStore struct {
	schedules    []mockScheduleEntry
	addErr       error
	removeErr    error
	nextID       int64
	lastFresh    bool
	lastInputMsg string
	lastCallID   string
}

type mockScheduleEntry struct {
	id          int64
	cronExpr    string
	oneShotAt   *time.Time
	inputMsg    string
	lastFiredAt *time.Time
	fresh       bool
}

func (s *mockScheduleStore) ListSchedules(_ context.Context, _ int64) ([]sessionwire.Schedule, error) {
	result := make([]sessionwire.Schedule, len(s.schedules))
	for i := range s.schedules {
		entry := s.schedules[i]
		result[i] = sessionwire.Schedule{
			ID:           entry.id,
			CronExpr:     entry.cronExpr,
			OneShotAt:    entry.oneShotAt,
			InputMessage: entry.inputMsg,
			LastFiredAt:  entry.lastFiredAt,
			Fresh:        entry.fresh,
		}
	}
	return result, nil
}

func (s *mockScheduleStore) RemoveSchedule(_ context.Context, _ int64, scheduleID int64) error {
	if s.removeErr != nil {
		return s.removeErr
	}
	for i, e := range s.schedules {
		if e.id == scheduleID {
			s.schedules = append(s.schedules[:i], s.schedules[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("schedule %d not found", scheduleID)
}

func (s *mockScheduleStore) AddRecurring(
	_ context.Context,
	_ int64,
	cronExpr string,
	inputMessage string,
	fresh bool,
) (sessionwire.CreatedSchedule, error) {
	if s.addErr != nil {
		return sessionwire.CreatedSchedule{}, s.addErr
	}
	s.lastFresh = fresh
	s.lastInputMsg = inputMessage
	id := s.nextID
	if id == 0 {
		id = 1
	}
	entry := mockScheduleEntry{id: id, cronExpr: cronExpr, inputMsg: inputMessage}
	s.schedules = append(s.schedules, entry)

	created := sessionwire.CreatedSchedule{ID: id, NextFire: time.Now().Add(time.Hour).UTC()}
	return created, nil
}

func (s *mockScheduleStore) AddSleep(
	_ context.Context,
	_ int64,
	callID string,
	wakeAt time.Time,
	result string,
) (sessionwire.CreatedSchedule, error) {
	if s.addErr != nil {
		return sessionwire.CreatedSchedule{}, s.addErr
	}

	s.lastCallID = callID
	id := s.nextID
	if id == 0 {
		id = 1
	}

	s.schedules = append(s.schedules, mockScheduleEntry{
		id:        id,
		oneShotAt: &wakeAt,
		inputMsg:  result,
	})

	return sessionwire.CreatedSchedule{ID: id, NextFire: wakeAt.UTC()}, nil
}
