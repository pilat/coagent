package localapi

import (
	"context"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

func (pipelineService) StartRun(
	ctx context.Context, req *coagentv1.StartRunRequest,
) (*coagentv1.StartRunResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if req.GetIdempotencyKey() == "" || len(req.GetIdempotencyKey()) > maxIdempotencyKeyBytes {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "idempotency_key must be 1-128 bytes")
	}

	id, err := author.control.StartRun(ctx, controllerapi.RunStart{
		PipelineID: req.GetPipelineId(), Inputs: req.GetInputs(), IdempotencyKey: req.GetIdempotencyKey(),
	})
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.StartRunResponse{RunId: id}, nil
}

func (pipelineService) ListRuns(
	ctx context.Context, req *coagentv1.ListRunsRequest,
) (*coagentv1.ListRunsResponse, error) {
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

	query := controllerapi.RunQuery{
		PipelineID: req.GetPipelineId(), BeforeID: req.GetBeforeId(), Limit: int(req.GetLimit()),
	}
	if req.GetWorkDir() != "" {
		query.WorkDirs = []string{req.GetWorkDir()}
	}

	if req.GetState() != coagentv1.RunState_RUN_STATE_UNSPECIFIED {
		query.State = word(runStates, req.GetState())
	}

	runs, more, err := author.control.ListRuns(ctx, query)
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.ListRunsResponse{HasMore: more}
	for _, item := range runs {
		response.Runs = append(response.Runs, runRow(item))
	}

	return response, nil
}

func (pipelineService) GetRun(ctx context.Context, req *coagentv1.GetRunRequest) (*coagentv1.GetRunResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	details, err := author.control.Run(ctx, req.GetRunId())
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.GetRunResponse{
		Run: runRow(details.Run), Pipeline: pipelineRow(details.Pipeline), Inputs: details.Inputs,
		Executions: executionRows(details.Executions),
	}, nil
}

func (pipelineService) StopRun(
	ctx context.Context, req *coagentv1.StopRunRequest,
) (*coagentv1.StopRunResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if err := author.control.StopRun(ctx, req.GetRunId()); err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.StopRunResponse{}, nil
}

func (pipelineService) RunAgain(
	ctx context.Context, req *coagentv1.RunAgainRequest,
) (*coagentv1.RunAgainResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if err := author.control.RunAgain(ctx, req.GetRunId(), req.GetBlock(), int(req.GetItem())); err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.RunAgainResponse{}, nil
}
