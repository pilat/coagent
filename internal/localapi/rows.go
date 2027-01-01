package localapi

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionevent"
)

func outputRow(row controllerapi.ChatOutput) *coagentv1.OutputRow {
	kind := coagentv1.OutputType_OUTPUT_TYPE_UNSPECIFIED

	switch row.Type {
	case controllerapi.OutputMessage:
		kind = coagentv1.OutputType_OUTPUT_TYPE_MESSAGE
	case controllerapi.OutputSessionOpened:
		kind = coagentv1.OutputType_OUTPUT_TYPE_SESSION_OPENED
	case controllerapi.OutputSessionReplaced:
		kind = coagentv1.OutputType_OUTPUT_TYPE_SESSION_REPLACED
	case controllerapi.OutputSessionClosed:
		kind = coagentv1.OutputType_OUTPUT_TYPE_SESSION_CLOSED
	}

	output := &coagentv1.OutputRow{
		Id:          row.ID,
		SessionId:   row.SessionID,
		SessionName: row.Name,
		Type:        kind,
		Content:     row.Content,
		Kind: outputKind(
			row.Kind,
		),
		SignalSessionId: row.SignalSessionID,
		SignalRunId:     row.SignalRunID,
		InputId:         row.InputID,
	}
	if !row.CreatedAt.IsZero() {
		output.CreatedAt = timestamppb.New(row.CreatedAt)
	}

	if row.File != nil {
		output.File = fileInfo(*row.File)
	}

	for _, call := range row.ToolCalls {
		output.ToolCalls = append(output.ToolCalls, toolCall(call))
	}

	return output
}

func outputKind(kind string) coagentv1.OutputKind {
	switch kind {
	case "":
		return coagentv1.OutputKind_OUTPUT_KIND_UNSPECIFIED
	case "step":
		return coagentv1.OutputKind_OUTPUT_KIND_STEP
	case "answer":
		return coagentv1.OutputKind_OUTPUT_KIND_ANSWER
	default:
		return coagentv1.OutputKind_OUTPUT_KIND_NOTICE
	}
}

func outputRows(rows []controllerapi.ChatOutput) []*coagentv1.OutputRow {
	outputs := make([]*coagentv1.OutputRow, 0, len(rows))
	for _, row := range rows {
		outputs = append(outputs, outputRow(row))
	}

	return outputs
}

func runtimeState(state sessionevent.State) coagentv1.RuntimeState {
	switch state {
	case sessionevent.StateRunning:
		return coagentv1.RuntimeState_RUNTIME_STATE_RUNNING
	case sessionevent.StateIdle:
		return coagentv1.RuntimeState_RUNTIME_STATE_IDLE
	case sessionevent.StateError:
		return coagentv1.RuntimeState_RUNTIME_STATE_ERROR
	default:
		return coagentv1.RuntimeState_RUNTIME_STATE_UNSPECIFIED
	}
}

func subagentRow(info controllerapi.SubagentInfo) *coagentv1.Subagent {
	row := &coagentv1.Subagent{
		SessionId:     info.SessionID,
		ParentId:      info.ParentID,
		Depth:         int32(info.Depth),
		Description:   info.Description,
		AgentType:     info.AgentType,
		Model:         info.Model,
		State:         subagentState(info.State),
		Background:    info.Background,
		CreatedAt:     timestamppb.New(info.CreatedAt),
		ResultPreview: info.ResultPreview,
		TaskCallId:    info.TaskCallID,
	}
	if info.LatestToolCall != nil {
		row.LatestToolCall = toolCall(*info.LatestToolCall)
	}

	for _, round := range info.Rounds {
		row.Rounds = append(row.Rounds, &coagentv1.SubagentRound{
			Seq: round.Seq, Background: round.Background, Reconstructed: round.Reconstructed,
			Start: subagentRoundStart(round.Start), StartedAt: optionalTimestamp(round.StartedAt),
			FromSessionId: round.FromSessionID, FromOutputId: round.FromOutputID, FromRound: round.FromRound,
			End: subagentRoundEnd(round.End), Incomplete: round.Incomplete, EndedAt: optionalTimestamp(round.EndedAt),
			DeliveredAt: optionalTimestamp(round.DeliveredAt), ToOutputId: round.ToOutputID, ToRound: round.ToRound,
		})
	}

	return row
}

func subagentRoundStart(start string) coagentv1.SubagentRoundStart {
	switch start {
	case controllerapi.RoundStartSpawn:
		return coagentv1.SubagentRoundStart_SUBAGENT_ROUND_START_SPAWN
	case controllerapi.RoundStartFollowUp:
		return coagentv1.SubagentRoundStart_SUBAGENT_ROUND_START_FOLLOW_UP
	case controllerapi.RoundStartWake:
		return coagentv1.SubagentRoundStart_SUBAGENT_ROUND_START_WAKE
	case controllerapi.RoundStartUnrecorded:
		return coagentv1.SubagentRoundStart_SUBAGENT_ROUND_START_UNRECORDED
	default:
		return coagentv1.SubagentRoundStart_SUBAGENT_ROUND_START_UNSPECIFIED
	}
}

func subagentRoundEnd(end string) coagentv1.SubagentRoundEnd {
	switch end {
	case "":
		return coagentv1.SubagentRoundEnd_SUBAGENT_ROUND_END_OPEN
	case controllerapi.RoundEndCompleted:
		return coagentv1.SubagentRoundEnd_SUBAGENT_ROUND_END_COMPLETED
	case controllerapi.RoundEndFailed:
		return coagentv1.SubagentRoundEnd_SUBAGENT_ROUND_END_FAILED
	case controllerapi.RoundEndStopped:
		return coagentv1.SubagentRoundEnd_SUBAGENT_ROUND_END_STOPPED
	case controllerapi.RoundEndKilled:
		return coagentv1.SubagentRoundEnd_SUBAGENT_ROUND_END_KILLED
	case controllerapi.RoundEndUnrecorded:
		return coagentv1.SubagentRoundEnd_SUBAGENT_ROUND_END_UNRECORDED
	default:
		return coagentv1.SubagentRoundEnd_SUBAGENT_ROUND_END_UNSPECIFIED
	}
}

func optionalTimestamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}

	return timestamppb.New(*t)
}

func subagentState(state string) coagentv1.SubagentState {
	switch state {
	case controllerapi.SubagentQueued:
		return coagentv1.SubagentState_SUBAGENT_STATE_QUEUED
	case controllerapi.SubagentRunning:
		return coagentv1.SubagentState_SUBAGENT_STATE_RUNNING
	case controllerapi.SubagentCompleted:
		return coagentv1.SubagentState_SUBAGENT_STATE_COMPLETED
	case controllerapi.SubagentFailed:
		return coagentv1.SubagentState_SUBAGENT_STATE_FAILED
	case controllerapi.SubagentStopped:
		return coagentv1.SubagentState_SUBAGENT_STATE_STOPPED
	case controllerapi.SubagentKilled:
		return coagentv1.SubagentState_SUBAGENT_STATE_KILLED
	default:
		return coagentv1.SubagentState_SUBAGENT_STATE_UNSPECIFIED
	}
}

var subagentMessageRoles = map[string]coagentv1.SubagentMessageRole{
	controllerapi.MessageRoleUser:      coagentv1.SubagentMessageRole_SUBAGENT_MESSAGE_ROLE_USER,
	controllerapi.MessageRoleAssistant: coagentv1.SubagentMessageRole_SUBAGENT_MESSAGE_ROLE_ASSISTANT,
	controllerapi.MessageRoleTool:      coagentv1.SubagentMessageRole_SUBAGENT_MESSAGE_ROLE_TOOL,
	controllerapi.MessageRoleSummary:   coagentv1.SubagentMessageRole_SUBAGENT_MESSAGE_ROLE_SUMMARY,
}

func subagentMessage(info controllerapi.SubagentMessageInfo) *coagentv1.SubagentMessage {
	msg := &coagentv1.SubagentMessage{
		Id: info.ID, Role: subagentMessageRoles[info.Role], Text: info.Text, Clipped: info.Clipped,
		ToolName: info.ToolName, ToolCallId: info.ToolCallID, ToolError: info.ToolError,
		Reasoning: info.Reasoning, Compacted: info.Compacted, Round: info.Round,
	}
	if !info.CreatedAt.IsZero() {
		msg.CreatedAt = timestamppb.New(info.CreatedAt)
	}

	for _, call := range info.ToolCalls {
		msg.ToolCalls = append(msg.ToolCalls, toolCall(call))
	}

	return msg
}
