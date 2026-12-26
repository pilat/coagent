package daemon

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
)

// Skills uses the tree's sources so the operator sees the same skills as its sessions.
func (s *Service) Skills(ctx context.Context, sessionID int64) ([]controllerapi.ConfigSkillInfo, error) {
	record, err := s.store.GetSession(ctx, sessionID)
	if err != nil || record == nil {
		return nil, fmt.Errorf("session %d not found", sessionID)
	}

	if record.ParentID != 0 {
		return nil, fmt.Errorf("session %d is not a root session", sessionID)
	}

	list, err := readFromAgent(ctx, s, sessionID, s.agents.server.ListSkills)
	if errors.Is(err, controllerapi.ErrUnavailable) {
		return nil, err
	}

	// Clients get the built-in commands beside this list, so a final failure must not fail it.
	if err != nil {
		logger.Ctx(ctx).Named("daemon.skills").Warn("list_skills",
			zap.Int64("session_id", sessionID), zap.Error(err))

		return nil, nil
	}

	skills := make([]controllerapi.ConfigSkillInfo, len(list))
	for index, skill := range list {
		skills[index] = controllerapi.ConfigSkillInfo{
			Name:        skill.Name,
			Description: skill.Description,
		}
	}

	return skills, nil
}
