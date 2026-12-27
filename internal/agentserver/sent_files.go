package agentserver

import (
	"context"
	"errors"
	"io"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/logger"
)

// CheckSentFile checks a root's stream without retaining its file or registered values.
func (s *Server) CheckSentFile(
	ctx context.Context,
	stream agentv1connect.SentFileServiceCheckSentFileServerStream,
) (*agentv1.CheckSentFileResponse, error) {
	first, err := stream.Receive()
	if err != nil {
		return nil, callError(err)
	}

	if _, err := s.rootCaller(ctx, first.GetSessionId()); err != nil {
		return nil, err
	}

	scanner := logger.NewSecretScanner()
	scanner.Write(first.GetContent())

	for {
		part, err := stream.Receive()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, callError(err)
		}

		scanner.Write(part.GetContent())
	}

	return &agentv1.CheckSentFileResponse{ContainsSecret: scanner.Found()}, nil
}
