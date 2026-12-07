package localapi

import (
	"context"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

var toolCallStates = map[string]coagentv1.ToolCallState{
	controllerapi.ToolCallPending:   coagentv1.ToolCallState_TOOL_CALL_STATE_PENDING,
	controllerapi.ToolCallCompleted: coagentv1.ToolCallState_TOOL_CALL_STATE_COMPLETED,
	controllerapi.ToolCallFailed:    coagentv1.ToolCallState_TOOL_CALL_STATE_FAILED,
}

func (sessionService) GetToolCall(
	ctx context.Context, req *coagentv1.GetToolCallRequest,
) (*coagentv1.GetToolCallResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if req.GetMaxBytes() < 1 || req.GetMaxBytes() > 1048576 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "max_bytes must be between 1 and 1048576")
	}

	if req.GetToolCallId() == "" {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "tool_call_id must not be empty")
	}

	detail, err := author.chat.ToolCall(ctx, req.GetSessionId(), req.GetToolCallId(), int(req.GetMaxBytes()))
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.GetToolCallResponse{
		ToolCall:             toolCall(detail.Call),
		Arguments:            detail.Arguments.Text,
		OmittedArgumentBytes: detail.Arguments.OmittedBytes,
		Result:               detail.Result.Text,
		OmittedResultBytes:   detail.Result.OmittedBytes,
	}, nil
}

func toolCall(call controllerapi.ToolCallInfo) *coagentv1.ToolCall {
	return &coagentv1.ToolCall{
		Id:       call.ID,
		Name:     call.Name,
		Argument: call.Argument,
		State:    toolCallStates[call.State],
	}
}
