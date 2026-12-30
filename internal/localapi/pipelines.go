package localapi

import (
	"context"
	"path/filepath"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/v1"
)

type pipelineService struct{}

func (pipelineService) ListPipelines(
	ctx context.Context, req *coagentv1.ListPipelinesRequest,
) (*coagentv1.ListPipelinesResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	pipelines, err := author.control.ListPipelines(ctx, req.GetWorkDir())
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.ListPipelinesResponse{}
	for _, definition := range pipelines {
		response.Pipelines = append(response.Pipelines, pipelineRow(definition))
	}

	return response, nil
}

func (pipelineService) SavePipeline(
	ctx context.Context, req *coagentv1.SavePipelineRequest,
) (*coagentv1.SavePipelineResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if !filepath.IsAbs(req.GetWorkDir()) {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "work_dir must be an absolute path")
	}

	if req.GetPipeline() == nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "pipeline is required")
	}

	saved, problems, err := author.control.SavePipeline(ctx, req.GetWorkDir(), sentPipeline(req.GetPipeline()))
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.SavePipelineResponse{}
	for _, problem := range problems {
		response.Problems = append(
			response.Problems,
			&coagentv1.PipelineProblem{
				Block: problem.Block, Text: problem.Text, ConnectionTo: problem.ConnectionTo,
			},
		)
	}

	if len(problems) == 0 {
		response.Pipeline = pipelineRow(saved)
	}

	return response, nil
}

func (pipelineService) RemovePipeline(
	ctx context.Context, req *coagentv1.RemovePipelineRequest,
) (*coagentv1.RemovePipelineResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if err := author.control.RemovePipeline(ctx, req.GetPipelineId()); err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.RemovePipelineResponse{}, nil
}
