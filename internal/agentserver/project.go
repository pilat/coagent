package agentserver

import (
	"context"
	"strings"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/projectchat"
)

// ListPipelines leaves the check that the caller is a project's chat to the host, as every call here does.
func (s *Server) ListPipelines(
	ctx context.Context, request *agentv1.ListPipelinesRequest,
) (*agentv1.ListPipelinesResponse, error) {
	text, err := s.askProject(ctx, request, func(id int64) (string, error) {
		return s.project.ListPipelines(ctx, id)
	})
	if err != nil {
		return nil, err
	}

	return &agentv1.ListPipelinesResponse{Text: text}, nil
}

// ReadPipeline returns the document of one pipeline by its name.
func (s *Server) ReadPipeline(
	ctx context.Context, request *agentv1.ReadPipelineRequest,
) (*agentv1.ReadPipelineResponse, error) {
	text, err := s.askProject(ctx, request, func(id int64) (string, error) {
		return s.project.ReadPipeline(ctx, id, request.GetPipeline())
	})
	if err != nil {
		return nil, err
	}

	return &agentv1.ReadPipelineResponse{Text: text}, nil
}

// SavePipeline hands the document on as it came; the host reads and judges it.
func (s *Server) SavePipeline(
	ctx context.Context, request *agentv1.SavePipelineRequest,
) (*agentv1.SavePipelineResponse, error) {
	text, err := s.askProject(ctx, request, func(id int64) (string, error) {
		return s.project.SavePipeline(ctx, id, projectchat.Save{
			PipelineID: request.GetPipelineId(), Revision: request.GetRevision(), Document: request.GetDocument(),
		})
	})
	if err != nil {
		return nil, err
	}

	return &agentv1.SavePipelineResponse{Text: text}, nil
}

// ListRuns returns the newest runs that fit the request.
func (s *Server) ListRuns(
	ctx context.Context, request *agentv1.ListRunsRequest,
) (*agentv1.ListRunsResponse, error) {
	text, err := s.askProject(ctx, request, func(id int64) (string, error) {
		return s.project.ListRuns(ctx, id, request.GetPipeline(), request.GetState())
	})
	if err != nil {
		return nil, err
	}

	return &agentv1.ListRunsResponse{Text: text}, nil
}

// ReadRun returns how one run stands.
func (s *Server) ReadRun(
	ctx context.Context, request *agentv1.ReadRunRequest,
) (*agentv1.ReadRunResponse, error) {
	text, err := s.askProject(ctx, request, func(id int64) (string, error) {
		return s.project.ReadRun(ctx, id, request.GetRunId(), request.GetBlock(), int(request.GetItem()))
	})
	if err != nil {
		return nil, err
	}

	return &agentv1.ReadRunResponse{Text: text}, nil
}

// StartRun launches a pipeline in the name of the chat.
func (s *Server) StartRun(
	ctx context.Context, request *agentv1.StartRunRequest,
) (*agentv1.StartRunResponse, error) {
	text, err := s.askProject(ctx, request, func(id int64) (string, error) {
		return s.project.StartRun(ctx, id, request.GetPipeline(), request.GetInputs())
	})
	if err != nil {
		return nil, err
	}

	return &agentv1.StartRunResponse{Text: text}, nil
}

// StopRun ends a run in the name of the chat.
func (s *Server) StopRun(
	ctx context.Context, request *agentv1.StopRunRequest,
) (*agentv1.StopRunResponse, error) {
	text, err := s.askProject(ctx, request, func(id int64) (string, error) {
		return s.project.StopRun(ctx, id, request.GetRunId())
	})
	if err != nil {
		return nil, err
	}

	return &agentv1.StopRunResponse{Text: text}, nil
}

// SendToBlock leaves the target's authorization and the text's provenance to the host.
func (s *Server) SendToBlock(
	ctx context.Context, request *agentv1.SendToBlockRequest,
) (*agentv1.SendToBlockResponse, error) {
	text, err := s.askProject(ctx, request, func(id int64) (string, error) {
		return s.project.SendToBlock(ctx, id, request.GetTargetSessionId(), request.GetMessage())
	})
	if err != nil {
		return nil, err
	}

	return &agentv1.SendToBlockResponse{Text: text}, nil
}

func (s *Server) askProject(
	ctx context.Context, request interface{ GetSessionId() int64 }, ask func(callerID int64) (string, error),
) (string, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return "", err
	}

	text, err := ask(id)
	if err != nil {
		return "", callError(err)
	}

	// A program's output can hold any bytes; a protocol string cannot.
	return strings.ToValidUTF8(text, "\uFFFD"), nil
}
