package agentserver

import (
	"context"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

// AddSchedule derives the owner before recording recurring work or a suspended call's wake-up.
func (s *Server) AddSchedule(
	ctx context.Context,
	request *agentv1.AddScheduleRequest,
) (*agentv1.AddScheduleResponse, error) {
	owner, _, err := s.callerRecord(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	var created sessionwire.CreatedSchedule

	switch kind := request.GetKind().(type) {
	case *agentv1.AddScheduleRequest_Recurring:
		if err := requireRoot(owner); err != nil {
			return nil, err
		}

		recurring := kind.Recurring
		created, err = s.schedules.AddRecurring(
			ctx, owner.ID, recurring.GetCronExpr(), recurring.GetInputMessage(), recurring.GetFresh(),
		)
	case *agentv1.AddScheduleRequest_Sleep:
		sleep := kind.Sleep
		if err := sleep.GetWakeAt().CheckValid(); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "sleep wake time: %s", err)
		}

		created, err = s.schedules.AddSleep(
			ctx, owner.ID, sleep.GetToolCallId(), sleep.GetWakeAt().AsTime(), sleep.GetResult(),
		)
	default:
		return nil, connect.Errorf(connect.CodeInvalidArgument, "schedule kind is required")
	}

	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.AddScheduleResponse{
		ScheduleId: created.ID,
		NextFire:   timestamppb.New(created.NextFire),
	}, nil
}

// ListSchedules includes every row owned by the checked root, including sleep rows.
func (s *Server) ListSchedules(
	ctx context.Context,
	request *agentv1.ListSchedulesRequest,
) (*agentv1.ListSchedulesResponse, error) {
	owner, err := s.rootCaller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	schedules, err := s.schedules.ListSchedules(ctx, owner.ID)
	if err != nil {
		return nil, callError(err)
	}

	response := &agentv1.ListSchedulesResponse{}

	for _, schedule := range schedules {
		response.Schedules = append(response.Schedules, scheduleMessage(schedule))
	}

	return response, nil
}

// RemoveSchedule leaves ownership enforcement to the ledger using the checked root's id.
func (s *Server) RemoveSchedule(
	ctx context.Context,
	request *agentv1.RemoveScheduleRequest,
) (*agentv1.RemoveScheduleResponse, error) {
	owner, err := s.rootCaller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	if err := s.schedules.RemoveSchedule(ctx, owner.ID, request.GetScheduleId()); err != nil {
		return nil, callError(err)
	}

	return &agentv1.RemoveScheduleResponse{}, nil
}

// HasPendingBackgroundWait asks the durable producer state for the checked session.
func (s *Server) HasPendingBackgroundWait(
	ctx context.Context,
	request *agentv1.HasPendingBackgroundWaitRequest,
) (*agentv1.HasPendingBackgroundWaitResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	pending, err := s.store.HasPendingBackgroundWait(ctx, id)
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.HasPendingBackgroundWaitResponse{Pending: pending}, nil
}

func scheduleMessage(schedule sessionwire.Schedule) *agentv1.Schedule {
	message := &agentv1.Schedule{
		Id:           schedule.ID,
		CronExpr:     schedule.CronExpr,
		InputMessage: schedule.InputMessage,
		Fresh:        schedule.Fresh,
	}

	if schedule.OneShotAt != nil {
		message.OneShotAt = timestamppb.New(*schedule.OneShotAt)
	}

	if schedule.LastFiredAt != nil {
		message.LastFiredAt = timestamppb.New(*schedule.LastFiredAt)
	}

	return message
}
