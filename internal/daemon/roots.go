package daemon

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// CreateSession creates and starts a root in its project directory.
// It commits its opened row and first input with the session.
func (s *Service) CreateSession(
	ctx context.Context,
	projectID int64,
	prompt, model string,
	attrs map[string]any,
) (int64, error) {
	if attrs == nil {
		attrs = map[string]any{}
	}

	create, err := s.newRoot(ctx, projectID, model)
	if err != nil {
		return 0, err
	}

	create.Attributes = attrs
	create.Input = sessionstore.Input{Source: sessionwire.InputSourceUser, Content: prompt}

	record, _, err := s.store.CreateRoot(ctx, create)
	if err != nil {
		return 0, fmt.Errorf("create manager root: %w", err)
	}

	if err := s.startCreated(ctx, record.ID); err != nil {
		return 0, err
	}

	return record.ID, nil
}

// OpenProjectChat returns the project's live chat, creating an empty root if needed.
func (s *Service) OpenProjectChat(ctx context.Context, projectID int64) (int64, error) {
	create, err := s.newRoot(ctx, projectID, "")
	if err != nil {
		return 0, err
	}

	if err := s.environments.CheckFolder(ctx, create.WorkDir); err != nil {
		return 0, fmt.Errorf("check the project's folder: %w", err)
	}

	id, err := s.store.OpenProjectChat(ctx, create)
	if err != nil {
		return 0, fmt.Errorf("%w", err)
	}

	return id, nil
}

// newRoot settles what every root of a project starts with; an empty model is the server's default.
func (s *Service) newRoot(ctx context.Context, projectID int64, model string) (sessionstore.RootCreate, error) {
	workDir, err := s.store.GetProjectWorkDir(ctx, projectID)
	if err != nil {
		return sessionstore.RootCreate{}, fmt.Errorf("resolve project %d: %w", projectID, err)
	}

	if model == "" {
		model = s.models.defaultModel
	}

	level, err := s.models.effort(model, "", "")
	if err != nil {
		return sessionstore.RootCreate{}, fmt.Errorf("resolve reasoning level for model %s: %w", model, err)
	}

	projectName, err := s.store.GetProjectName(ctx, projectID)
	if err != nil {
		return sessionstore.RootCreate{}, fmt.Errorf("resolve project name: %w", err)
	}

	return sessionstore.RootCreate{
		ProjectID: projectID, Name: projectName, WorkDir: workDir, Model: model, ReasoningLevel: level,
	}, nil
}

// startCreated kills a new root whose launch fails, so no live record outlives a failed create.
func (s *Service) startCreated(ctx context.Context, sessionID int64) error {
	if err := s.start(ctx, sessionID); err != nil {
		// The kill marker must persist even if the request was cancelled.
		if _, killErr := s.store.MarkSessionKilledWithOutput(
			context.WithoutCancel(ctx),
			sessionID,
			0,
		); killErr != nil {
			logger.Ctx(ctx).Named("daemon.manager").Warn("cleanup_orphaned_session",
				zap.Int64("session_id", sessionID), zap.Error(killErr))
		}

		return err
	}

	return nil
}
