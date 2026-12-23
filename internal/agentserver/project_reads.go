package agentserver

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Branch asks beside the work directory so status needs no server Git access.
func (s *Server) Branch(ctx context.Context, rootID int64) (string, error) {
	answer, err := s.readAnswer(ctx, rootID, &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_GetBranch{GetBranch: &agentv1.GetBranch{}},
	}, readTimeout, errAnswerOverdue)
	if err != nil {
		return "", err
	}

	return answer.GetBranch(), nil
}

// ListSkills gives marketplace refresh time without blocking the tree's control stream.
func (s *Server) ListSkills(ctx context.Context, rootID int64) ([]sessionwire.Skill, error) {
	answer, err := s.readAnswer(ctx, rootID, &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_ListSkills{ListSkills: &agentv1.ListSkills{SessionId: rootID}},
	}, skillsTimeout, nil)
	if err != nil {
		return nil, err
	}

	skills := make([]sessionwire.Skill, 0, len(answer.GetSkills()))
	for _, skill := range answer.GetSkills() {
		skills = append(skills, sessionwire.Skill{
			Name:        skill.GetName(),
			Description: skill.GetDescription(),
		})
	}

	return skills, nil
}
