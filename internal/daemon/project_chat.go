package daemon

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipelinetext"
	"github.com/pilat/coagent/internal/projectchat"
	"github.com/pilat/coagent/internal/sessionstore"
)

var _ agentserver.ProjectTools = projectChatHost{}

type projectChatHost struct{ s *Service }

func (s *Service) refuseAppProjectChat(ctx context.Context, id int64) error {
	_, chat, err := s.store.ChatProject(ctx, id)
	if err != nil {
		return fmt.Errorf("check for the project's chat: %w", err)
	}

	if chat {
		return fmt.Errorf("%w", controllerapi.ProjectChatWriteRefusal(id))
	}

	return nil
}

func (h projectChatHost) ListPipelines(ctx context.Context, callerID int64) (string, error) {
	project, err := h.project(ctx, callerID)
	if err != nil {
		return "", err
	}

	pipelines, err := h.pipelines(ctx, project)
	if err != nil {
		return "", err
	}

	return pipelinetext.PipelinesText(pipelines), nil
}

func (h projectChatHost) ReadPipeline(ctx context.Context, callerID int64, name string) (string, error) {
	project, err := h.project(ctx, callerID)
	if err != nil {
		return "", err
	}

	definition, err := h.pipeline(ctx, project, name)
	if err != nil {
		return "", err
	}

	text, err := pipelinetext.DocumentText(definition)
	if err != nil {
		return "", fmt.Errorf("%w", err)
	}

	return text, nil
}

func (h projectChatHost) SavePipeline(ctx context.Context, callerID int64, save projectchat.Save) (string, error) {
	project, err := h.project(ctx, callerID)
	if err != nil {
		return "", err
	}

	definition, err := pipelinetext.ParseDocument(save.Document)
	if err != nil {
		return "", fmt.Errorf("%w", err)
	}

	pipelines, err := h.pipelines(ctx, project)
	if err != nil {
		return "", err
	}

	if err := prepareChatSave(&definition, pipelines, save); err != nil {
		return "", err
	}

	if image := definition.Image; image != "" &&
		!slices.ContainsFunc(pipelines, func(p controllerapi.Pipeline) bool { return p.Image == image }) {
		return fmt.Sprintf("Only the operator can bring a new image into this project. "+
			"Keep the image as it was, and ask the operator to set %q in the pipeline's Run starts panel.", image), nil
	}

	definition.SavedBy = controllerapi.SavedByChat

	saved, problems, err := h.s.SavePipeline(ctx, project.ID, definition)
	if err != nil {
		return "", err
	}

	if len(problems) > 0 {
		return pipelinetext.ProblemsText(problems), nil
	}

	return fmt.Sprintf("Saved pipeline %q as revision %d. Runs that start from now on follow it.",
		saved.Name, saved.Revision), nil
}

func (h projectChatHost) SendToBlock(
	ctx context.Context, callerID, sessionID int64, message string,
) (string, error) {
	project, err := h.project(ctx, callerID)
	if err != nil {
		return "", err
	}

	target, err := h.s.store.GetSession(ctx, sessionID)
	if err != nil || target.ParentID != 0 || target.ProjectID != project.ID {
		return "", fmt.Errorf("this project has no session #%d", sessionID)
	}

	execution, err := h.s.pipelines.SessionExecution(ctx, sessionID)
	if err != nil {
		return "", fmt.Errorf("look for the block of session %d: %w", sessionID, err)
	}

	if execution.ID != 0 && execution.State.Ended() {
		return "", fmt.Errorf("block %q of run #%d has ended; a message would no longer change the run",
			execution.Block, execution.RunID)
	}

	from, err := h.delegate(ctx, callerID)
	if err != nil {
		return "", err
	}

	id, _, err := orchestratorHost(h).send(ctx, from, sessionID, message, "", nil)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("Message queued for session #%d.", id), nil
}

func (h projectChatHost) project(ctx context.Context, callerID int64) (sessionstore.ProjectRow, error) {
	project, chat, err := h.s.store.ChatProject(ctx, callerID)
	if err != nil {
		return sessionstore.ProjectRow{}, fmt.Errorf("check the caller: %w", err)
	}

	if !chat {
		return sessionstore.ProjectRow{}, errors.New("this session is not the chat of its project")
	}

	return project, nil
}

func (h projectChatHost) delegate(ctx context.Context, callerID int64) (delegate, error) {
	chat, err := h.s.store.GetSession(ctx, callerID)
	if err != nil {
		return delegate{}, fmt.Errorf("load the project's chat: %w", err)
	}

	return delegate{root: chat, chat: true}, nil
}

func (h projectChatHost) pipelines(
	ctx context.Context, project sessionstore.ProjectRow,
) ([]controllerapi.Pipeline, error) {
	pipelines, err := h.s.pipelines.Pipelines(ctx, project.WorkDir)
	if err != nil {
		return nil, fmt.Errorf("read the project's pipelines: %w", err)
	}

	return pipelines, nil
}

func (h projectChatHost) pipeline(
	ctx context.Context, project sessionstore.ProjectRow, name string,
) (controllerapi.Pipeline, error) {
	pipelines, err := h.pipelines(ctx, project)
	if err != nil {
		return controllerapi.Pipeline{}, err
	}

	return namedPipeline(pipelines, name)
}

func namedPipeline(pipelines []controllerapi.Pipeline, name string) (controllerapi.Pipeline, error) {
	at := slices.IndexFunc(pipelines, func(p controllerapi.Pipeline) bool { return p.Name == name })
	if at >= 0 {
		return pipelines[at], nil
	}

	if len(pipelines) == 0 {
		return controllerapi.Pipeline{}, fmt.Errorf("this project has no pipeline %q; it has none yet", name)
	}

	known := make([]string, 0, len(pipelines))
	for _, definition := range pipelines {
		known = append(known, definition.Name)
	}

	return controllerapi.Pipeline{}, fmt.Errorf(
		"this project has no pipeline %q; it has: %s", name, strings.Join(known, ", "))
}

func prepareChatSave(
	definition *controllerapi.Pipeline,
	pipelines []controllerapi.Pipeline,
	save projectchat.Save,
) error {
	if save.PipelineID != 0 {
		at := slices.IndexFunc(pipelines, func(p controllerapi.Pipeline) bool { return p.ID == save.PipelineID })
		if at < 0 {
			return fmt.Errorf("this project has no pipeline #%d", save.PipelineID)
		}

		current := pipelines[at]
		if _, err := pipelinetext.DocumentText(current); err != nil {
			return fmt.Errorf("%w", err)
		}

		definition.ID, definition.Revision = current.ID, save.Revision
	} else if save.Revision != 0 {
		return errors.New("a pipeline id is required when giving a revision")
	}

	if _, err := pipelinetext.DocumentText(*definition); err != nil {
		return fmt.Errorf("%w", err)
	}

	return nil
}

func (s *Service) hosts() agentserver.Hosts {
	return struct {
		orchestratorHost
		projectChatHost
	}{orchestratorHost: orchestratorHost{s: s}, projectChatHost: projectChatHost{s: s}}
}
