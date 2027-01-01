package localapi

import (
	"context"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

func (sessionService) ListSessions(
	ctx context.Context,
	req *coagentv1.ListSessionsRequest,
) (*coagentv1.ListSessionsResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if req.GetLimit() < 0 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "limit must not be negative")
	}

	sessions, err := author.chat.ChatSessions(ctx, "")
	if err != nil {
		return nil, refusal(ctx, err)
	}

	sessions = sessionsAfter(sessions, req)
	response := &coagentv1.ListSessionsResponse{}

	if limit := int(req.GetLimit()); limit > 0 && len(sessions) > limit {
		sessions, response.HasMore = sessions[:limit], true
	}

	for _, session := range sessions {
		response.Sessions = append(response.Sessions, sessionSummary(session))
	}

	return response, nil
}

// sessionsAfter drops the roots up to the request's cursor from a newest-activity-first list.
func sessionsAfter(
	sessions []controllerapi.ChatSessionInfo,
	req *coagentv1.ListSessionsRequest,
) []controllerapi.ChatSessionInfo {
	if req.GetBeforeActivity() == nil && req.GetBeforeId() == 0 {
		return sessions
	}

	activity := req.GetBeforeActivity().AsTime()
	for i, session := range sessions {
		if session.Activity.Before(activity) || session.Activity.Equal(activity) && session.ID < req.GetBeforeId() {
			return sessions[i:]
		}
	}

	return nil
}

func (sessionService) ListSessionDetails(
	ctx context.Context,
	_ *coagentv1.ListSessionDetailsRequest,
) (*coagentv1.ListSessionDetailsResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	sessions, err := author.control.ListSessions(ctx)
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.ListSessionDetailsResponse{}
	for _, session := range sessions {
		response.Sessions = append(response.Sessions, sessionDetails(session))
	}

	return response, nil
}

func (sessionService) GetSessionKilled(
	ctx context.Context,
	req *coagentv1.GetSessionKilledRequest,
) (*coagentv1.GetSessionKilledResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	killed, err := author.chat.SessionKilled(ctx, req.GetSessionId())
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.GetSessionKilledResponse{Killed: killed}, nil
}

func (sessionService) GetOrchestratorMode(
	ctx context.Context,
	req *coagentv1.GetOrchestratorModeRequest,
) (*coagentv1.GetOrchestratorModeResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	on, err := author.chat.Orchestrator(ctx, "", req.GetSessionId())
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.GetOrchestratorModeResponse{On: on}, nil
}

func sessionSummary(session controllerapi.ChatSessionInfo) *coagentv1.SessionSummary {
	summary := &coagentv1.SessionSummary{
		Id: session.ID, Name: session.Name, Scheduled: session.Scheduled, ProjectName: session.ProjectName,
		Title: session.Title, WorkDir: session.WorkDir, Model: session.Model, Effort: session.ReasoningLevel,
		Status: session.Status, Orchestrator: session.Orchestrator, State: runtimeState(session.State),
		TurnOver: session.TurnOver, ContextTokens: int64(session.ContextTokens),
		ContextWindow: int64(session.ContextWindow), Temporary: session.Temporary,
		LastAskSender: inputSenders[session.LastAskSender], LastAskSenderSessionId: session.LastAskSenderSessionID,
		ProjectWorkDir: session.WorkDir, RunId: session.RunID, ProjectChat: session.ProjectChat,
	}
	if !session.Activity.IsZero() {
		summary.LastActivity = timestamppb.New(session.Activity)
	}

	if latest := session.Latest; latest != nil {
		row := outputRow(*latest)
		summary.LatestOutput = &coagentv1.OutputPreview{
			Id: row.GetId(), Type: row.GetType(), Kind: row.GetKind(), Preview: row.GetContent(),
			CreatedAt: row.GetCreatedAt(),
		}
	}

	return summary
}

func sessionDetails(session controllerapi.SessionInfo) *coagentv1.SessionDetails {
	details := &coagentv1.SessionDetails{
		Id: session.ID, WorkDir: session.WorkDir, Model: session.Model, Effort: session.ReasoningLevel,
		Status: session.Status, Killed: session.KilledAt != nil,
		Title: session.Title, ProjectName: session.ProjectName, CreatedAt: timestamppb.New(session.CreatedAt),
		RunId: session.RunID, ProjectChat: session.ProjectChat,
	}
	if session.KilledAt != nil {
		details.KilledAt = timestamppb.New(*session.KilledAt)
	}

	return details
}

func (sessionService) ListSubagents(
	ctx context.Context,
	req *coagentv1.ListSubagentsRequest,
) (*coagentv1.ListSubagentsResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	subagents, err := author.chat.Subagents(ctx, req.GetSessionId())
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.ListSubagentsResponse{}
	for _, subagent := range subagents {
		response.Subagents = append(response.Subagents, subagentRow(subagent))
	}

	return response, nil
}

func (sessionService) ListSubagentMessages(
	ctx context.Context,
	req *coagentv1.ListSubagentMessagesRequest,
) (*coagentv1.ListSubagentMessagesResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if err := pageLimit(req.GetLimit()); err != nil {
		return nil, err
	}

	if req.GetBeforeId() < 0 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "before_id must not be negative")
	}

	messages, more, err := author.chat.SubagentMessages(
		ctx, req.GetSubagentId(), req.GetBeforeId(), int(req.GetLimit()))
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.ListSubagentMessagesResponse{HasMore: more}
	for _, message := range messages {
		response.Messages = append(response.Messages, subagentMessage(message))
	}

	return response, nil
}
