package daemon

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (s *Service) clearLocked(ctx context.Context, sessionID, inputID int64, ending *treeEnding) (int64, error) {
	log := logger.Ctx(ctx).Named("manager.clear")

	rec, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return 0, fmt.Errorf("session %d not found", sessionID)
	}

	if rec.KilledAt != nil {
		return 0, fmt.Errorf("session %d is already killed", sessionID)
	}

	workDir, _ := s.store.GetProjectWorkDir(ctx, rec.ProjectID)
	projectName, _ := s.store.GetProjectName(ctx, rec.ProjectID)
	var newRec *sessionwire.SessionRecord

	if inputID > 0 {
		newRec, _, err = s.store.ReplaceRootForInput(ctx, sessionID, inputID, projectName, workDir)
	} else {
		newRec, _, err = s.store.ReplaceRoot(ctx, sessionID, projectName, workDir)
	}

	if err != nil {
		return 0, fmt.Errorf("replace manager session: %w", err)
	}

	s.agents.succeed(sessionID, newRec.ID)

	name := fmt.Sprintf("%s - %d", projectName, newRec.ID)
	s.publish(sessionID, sessionevent.Notification{
		Type:         sessionevent.NotifySessionCleared,
		OldSessionID: sessionID,
		NewSessionID: newRec.ID,
		Name:         name,
		WorkDir:      workDir,
		Attributes:   rec.Attributes,
	})

	if err := s.killLocked(ctx, sessionID, ending); err != nil {
		s.agents.release(sessionID)
		log.Warn("clear_kill_old_session_failed", zap.Int64("session_id", sessionID), zap.Error(err))
	}

	return newRec.ID, nil
}
