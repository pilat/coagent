package agentserver

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
)

// SaveMemory takes project ownership from the checked calling session.
func (s *Server) SaveMemory(
	ctx context.Context,
	request *agentv1.SaveMemoryRequest,
) (*agentv1.SaveMemoryResponse, error) {
	owner, _, err := s.callerRecord(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	id, err := s.memories.SaveMemory(ctx, owner.ProjectID, request.GetText())
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.SaveMemoryResponse{MemoryId: id}, nil
}

// DeleteMemory cannot address a memory outside the checked session's project.
func (s *Server) DeleteMemory(
	ctx context.Context,
	request *agentv1.DeleteMemoryRequest,
) (*agentv1.DeleteMemoryResponse, error) {
	owner, _, err := s.callerRecord(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	if err := s.memories.DeleteMemory(ctx, owner.ProjectID, request.GetMemoryId()); err != nil {
		return nil, callError(err)
	}

	return &agentv1.DeleteMemoryResponse{}, nil
}

// ListMemories exposes only curated entries in the checked session's project.
func (s *Server) ListMemories(
	ctx context.Context,
	request *agentv1.ListMemoriesRequest,
) (*agentv1.ListMemoriesResponse, error) {
	owner, _, err := s.callerRecord(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	memories, err := s.memories.ListMemoryTexts(ctx, owner.ProjectID)
	if err != nil {
		return nil, callError(err)
	}

	response := &agentv1.ListMemoriesResponse{}

	for _, memory := range memories {
		response.Memories = append(response.Memories, &agentv1.Memory{
			Id:   memory.ID,
			Text: memory.Text,
		})
	}

	return response, nil
}
