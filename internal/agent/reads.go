package agent

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/logger"
)

func (a *Agent) read(ctx context.Context, message *agentv1.AttachResponse) {
	a.work.Go(func() {
		var answer *agentv1.AnswerRequest
		var err error

		defer func() {
			if value := recover(); value != nil {
				logger.Ctx(ctx).Named("agent.read").Error("read_panic",
					zap.Any("panic", value), zap.Stack("stack"))

				err = fmt.Errorf("read files: panic: %v", value)
			}

			if ctx.Err() == nil {
				if answer == nil {
					answer = &agentv1.AnswerRequest{}
				}

				answer.RequestId = message.GetRequestId()
				a.answer(ctx, answer, err)
			}
		}()

		if a.tree.WorkDir == "" || a.tree.Sandbox == nil {
			err = errors.New("agent tree is required for reads")

			return
		}

		switch payload := message.GetMessage().(type) {
		case *agentv1.AttachResponse_ReadFile:
			answer, err = a.readFile(payload.ReadFile)
		case *agentv1.AttachResponse_PutFile:
			answer, err = a.putFile(payload.PutFile)
		case *agentv1.AttachResponse_InspectFiles:
			answer, err = a.inspectFiles(payload.InspectFiles)
		case *agentv1.AttachResponse_GetBranch:
			answer, err = a.branch(ctx)
		case *agentv1.AttachResponse_ListSkills:
			answer, err = a.listSkills(ctx, payload.ListSkills.GetSessionId())
		}
	})
}

func (a *Agent) branch(ctx context.Context) (*agentv1.AnswerRequest, error) {
	branch, err := git.New().Branch(ctx, a.tree.WorkDir)
	if err != nil {
		return nil, fmt.Errorf("read branch: %w", err)
	}

	return &agentv1.AnswerRequest{Branch: branch}, nil
}

func (a *Agent) listSkills(ctx context.Context, sessionID int64) (*agentv1.AnswerRequest, error) {
	sources, err := a.server.LoadSources(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load skill sources: %w", err)
	}

	skills := loader.New()
	if err := skills.LoadSkills(sources.Skills, a.tree.WorkDir); err != nil {
		logger.Ctx(ctx).Named("agent.read").Warn("load_skills", zap.Error(err))
	}

	answer := &agentv1.AnswerRequest{}

	for _, skill := range skills.ListUserInvocableSkills() {
		answer.Skills = append(answer.Skills, &agentv1.Skill{
			Name:        skill.Name,
			Description: skill.Description,
		})
	}

	return answer, nil
}
