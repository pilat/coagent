package agentclient

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

// AddSleep carries the call id beside its result so the timer can resolve that exact call.
func (c *Client) AddSleep(
	ctx context.Context,
	sessionID int64,
	callID string,
	wakeAt time.Time,
	result string,
) (sessionwire.CreatedSchedule, error) {
	response, err := c.schedules.AddSchedule(ctx, &agentv1.AddScheduleRequest{
		SessionId: sessionID,
		Kind: &agentv1.AddScheduleRequest_Sleep{Sleep: &agentv1.SleepSchedule{
			ToolCallId: callID,
			WakeAt:     timestamppb.New(wakeAt),
			Result:     result,
		}},
	})
	if err != nil {
		return sessionwire.CreatedSchedule{}, restoreError(err)
	}

	return createdSchedule(response), nil
}

// AddRecurring asks the server to attach recurring work to the checked root.
func (c *Client) AddRecurring(
	ctx context.Context,
	sessionID int64,
	cronExpr string,
	inputMessage string,
	fresh bool,
) (sessionwire.CreatedSchedule, error) {
	response, err := c.schedules.AddSchedule(ctx, &agentv1.AddScheduleRequest{
		SessionId: sessionID,
		Kind: &agentv1.AddScheduleRequest_Recurring{Recurring: &agentv1.RecurringSchedule{
			CronExpr:     cronExpr,
			InputMessage: inputMessage,
			Fresh:        fresh,
		}},
	})
	if err != nil {
		return sessionwire.CreatedSchedule{}, restoreError(err)
	}

	return createdSchedule(response), nil
}

// ListSchedules includes the root's sleep rows as well as recurring schedules.
func (c *Client) ListSchedules(ctx context.Context, sessionID int64) ([]sessionwire.Schedule, error) {
	response, err := c.schedules.ListSchedules(ctx, &agentv1.ListSchedulesRequest{SessionId: sessionID})
	if err != nil {
		return nil, restoreError(err)
	}

	var schedules []sessionwire.Schedule

	for _, message := range response.GetSchedules() {
		schedule := sessionwire.Schedule{
			ID:           message.GetId(),
			CronExpr:     message.GetCronExpr(),
			InputMessage: message.GetInputMessage(),
			Fresh:        message.GetFresh(),
		}

		if message.GetOneShotAt() != nil {
			at := message.GetOneShotAt().AsTime()
			schedule.OneShotAt = &at
		}

		if message.GetLastFiredAt() != nil {
			at := message.GetLastFiredAt().AsTime()
			schedule.LastFiredAt = &at
		}

		schedules = append(schedules, schedule)
	}

	return schedules, nil
}

// RemoveSchedule leaves ownership checks to the server and its schedule ledger.
func (c *Client) RemoveSchedule(ctx context.Context, sessionID, scheduleID int64) error {
	_, err := c.schedules.RemoveSchedule(ctx, &agentv1.RemoveScheduleRequest{
		SessionId:  sessionID,
		ScheduleId: scheduleID,
	})

	return restoreError(err)
}

// HasPendingBackgroundWait asks whether the calling session is still owed a producer completion.
func (c *Client) HasPendingBackgroundWait(ctx context.Context, sessionID int64) (bool, error) {
	response, err := c.schedules.HasPendingBackgroundWait(ctx, &agentv1.HasPendingBackgroundWaitRequest{
		SessionId: sessionID,
	})

	return response.GetPending(), restoreError(err)
}

func createdSchedule(response *agentv1.AddScheduleResponse) sessionwire.CreatedSchedule {
	return sessionwire.CreatedSchedule{
		ID:       response.GetScheduleId(),
		NextFire: response.GetNextFire().AsTime(),
	}
}
