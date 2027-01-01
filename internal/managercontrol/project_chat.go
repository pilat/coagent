package managercontrol

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (c *controller) OpenProjectChat(ctx context.Context, workDir string) (int64, error) {
	if err := requireManagerIdentity(c.managerID); err != nil {
		return 0, err
	}

	workDir = cleanDir(workDir)

	projectID, err := c.app.registeredProject(ctx, workDir)
	if err != nil {
		return 0, err
	}

	id, err := c.app.backend.OpenProjectChat(ctx, projectID)
	if err != nil {
		return 0, fmt.Errorf("open the project's chat: %w", err)
	}

	return id, nil
}

func (*appController) OpenProjectChat(context.Context, string) (int64, error) {
	return 0, fmt.Errorf("%w", controllerapi.OperatorRefusalError("an app cannot open a project's chat"))
}

// refuseProjectChat keeps from an app what the chat may do and the app may not: change pipelines.
func (c *appController) refuseProjectChat(ctx context.Context, root *sessionwire.SessionRecord) error {
	_, chat, err := c.operator.app.store.ChatProject(ctx, root.ID)
	if err != nil {
		return fmt.Errorf("check for the project's chat: %w", err)
	}

	if chat {
		return fmt.Errorf("%w", controllerapi.ProjectChatWriteRefusal(root.ID))
	}

	return nil
}
