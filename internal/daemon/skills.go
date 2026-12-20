package daemon

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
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
	if err != nil {
		return nil, err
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
