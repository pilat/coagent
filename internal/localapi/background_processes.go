package localapi

import (
	"context"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

func (sessionService) ListBackgroundProcesses(
	ctx context.Context, req *coagentv1.ListBackgroundProcessesRequest,
) (*coagentv1.ListBackgroundProcessesResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if err := pageLimit(req.GetLimit()); err != nil {
		return nil, err
	}

	rows, more, err := author.chat.BackgroundProcesses(ctx, req.GetSessionId(), req.GetBeforeId(), int(req.GetLimit()))
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.ListBackgroundProcessesResponse{HasMore: more}
	for _, row := range rows {
		response.Processes = append(response.Processes, backgroundProcess(row))
	}

	return response, nil
}

func (sessionService) GetBackgroundProcessOutput(
	ctx context.Context, req *coagentv1.GetBackgroundProcessOutputRequest,
) (*coagentv1.GetBackgroundProcessOutputResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if req.GetMaxBytes() < 1 || req.GetMaxBytes() > 1048576 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "max_bytes must be between 1 and 1048576")
	}

	output, err := author.chat.BackgroundProcessOutput(
		ctx,
		req.GetSessionId(),
		req.GetProcessId(),
		int(req.GetMaxBytes()),
	)
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.GetBackgroundProcessOutputResponse{
		Process: backgroundProcess(output.Process), Output: output.Output, OmittedBytes: output.OmittedBytes,
	}, nil
}

func backgroundProcess(info controllerapi.BackgroundProcessInfo) *coagentv1.BackgroundProcess {
	process := &coagentv1.BackgroundProcess{
		Id: info.ID, OwnerSessionId: info.OwnerSessionID, State: info.State,
		StartedAt: timestamppb.New(info.StartedAt), DeadlineAt: timestamppb.New(info.DeadlineAt),
		OutputBytes: info.OutputBytes, EndedAt: optionalTimestamp(info.EndedAt),
	}
	if info.ExitCode != nil {
		exit := int32(*info.ExitCode)
		process.ExitCode = &exit
	}

	if info.ToolCall != nil {
		process.ToolCall = &coagentv1.ToolCall{
			Id: info.ToolCall.ID, Name: info.ToolCall.Name, Argument: info.ToolCall.Argument,
		}
	}

	return process
}
