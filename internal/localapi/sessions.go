package localapi

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

const maxIdempotencyKeyBytes = 128

type sessionService struct {
	// Accepted sends must outlive client cancellation but end with the server.
	closing <-chan struct{}
}

func (sessionService) CreateSession(
	ctx context.Context,
	req *coagentv1.CreateSessionRequest,
) (*coagentv1.CreateSessionResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if !filepath.IsAbs(req.GetWorkDir()) {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "work_dir must be an absolute path")
	}

	if req.GetWorktreeName() != "" {
		return nil, refusal(ctx, fmt.Errorf(
			"%w; create one with git and start a session in its folder",
			controllerapi.ErrWorktreeCreation,
		))
	}

	id, err := author.control.CreateSession(ctx, controllerapi.SessionCreateData{
		WorkDir: req.GetWorkDir(), Model: req.GetModel(),
	})
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.CreateSessionResponse{SessionId: id}, nil
}

func (s sessionService) SendInput(
	ctx context.Context,
	req *coagentv1.SendInputRequest,
) (*coagentv1.SendInputResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if req.GetSessionId() <= 0 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "session_id must be positive")
	}

	text := req.GetText()
	if strings.TrimSpace(text) == "" && len(req.GetFilePaths()) == 0 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "text must not be blank")
	}

	if strings.TrimSpace(text) == "" {
		text = ""
	}

	if req.GetIdempotencyKey() == "" || len(req.GetIdempotencyKey()) > maxIdempotencyKeyBytes {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "idempotency_key must be 1-128 bytes")
	}

	ctx, cancel := s.sendContext(ctx)
	defer cancel()

	err = author.control.SendSessionMessage(ctx, controllerapi.SessionMessageData{
		SessionID:      req.GetSessionId(),
		Message:        text,
		IdempotencyKey: req.GetIdempotencyKey(),
		FilePaths:      req.GetFilePaths(),
	})
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.SendInputResponse{}, nil
}

func (s sessionService) StopSession(
	ctx context.Context,
	req *coagentv1.StopSessionRequest,
) (*coagentv1.StopSessionResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if req.GetSessionId() <= 0 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "session_id must be positive")
	}

	ctx, cancel := s.sendContext(ctx)
	defer cancel()

	id, err := author.control.StopSession(ctx, controllerapi.SessionStopData{SessionID: req.GetSessionId()})
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.StopSessionResponse{SessionId: id}, nil
}

func (s sessionService) KillSession(
	ctx context.Context,
	req *coagentv1.KillSessionRequest,
) (*coagentv1.KillSessionResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if req.GetSessionId() <= 0 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "session_id must be positive")
	}

	ctx, cancel := s.sendContext(ctx)
	defer cancel()

	id, err := author.control.KillSession(ctx, controllerapi.SessionKillData{SessionID: req.GetSessionId()})
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.KillSessionResponse{SessionId: id}, nil
}

func (sessionService) GetTurnOutcome(
	ctx context.Context,
	req *coagentv1.GetTurnOutcomeRequest,
) (*coagentv1.GetTurnOutcomeResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if req.GetSessionId() <= 0 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "session_id must be positive")
	}

	id, over, err := author.control.TurnOver(ctx, req.GetSessionId())
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.GetTurnOutcomeResponse{SessionId: id, Over: over}, nil
}

func refusal(ctx context.Context, err error) error {
	if denied, ok := errors.AsType[controllerapi.OperatorRefusalError](err); ok {
		return connect.Errorf(connect.CodePermissionDenied, "%s", denied)
	}

	if ctx.Err() != nil {
		return connect.Errorf(connect.CodeUnavailable, "the local API is closing")
	}

	if errors.Is(err, controllerapi.ErrPipelineChanged) {
		return connect.Errorf(connect.CodeAborted, "%s", controllerapi.ErrPipelineChanged)
	}

	if errors.Is(err, controllerapi.ErrNoPipeline) {
		return connect.Errorf(connect.CodeFailedPrecondition, "%s", controllerapi.ErrNoPipeline)
	}

	if errors.Is(err, controllerapi.ErrUnavailable) || errors.Is(err, controllerapi.ErrDockerUnavailable) ||
		errors.Is(err, controllerapi.ErrConfigurationUnreadable) {
		return connect.Errorf(connect.CodeUnavailable, "%s", err.Error())
	}

	if errors.Is(err, controllerapi.ErrConfigurationChanged) {
		return connect.Errorf(connect.CodeAborted, "%s", err.Error())
	}

	return connect.Errorf(connect.CodeFailedPrecondition, "%s", err.Error())
}
