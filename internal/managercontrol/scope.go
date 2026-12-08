package managercontrol

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
)

type projectScope []string

func (s projectScope) coversWorkDir(dir string) bool {
	return len(s) == 0 || slices.Contains(s, filepath.Clean(dir))
}

func (s projectScope) coversRoot(dir string, attrs map[string]any) bool {
	repo := controllerapi.WorktreeRepoRoot(attrs)

	return s.coversWorkDir(dir) || repo != "" && s.coversWorkDir(repo)
}

func (c *appController) root(ctx context.Context, id int64) (*sessionstore.SessionRecord, error) {
	if err := requireManagerIdentity(c.operator.managerID); err != nil {
		return nil, err
	}

	if id <= 0 {
		return nil, fmt.Errorf("#%d is not a live session", id)
	}

	record, err := c.operator.app.store.GetSession(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("session %d not found", id)
	}

	if err != nil {
		return nil, fmt.Errorf("load session %d: %w", id, err)
	}

	dir, err := c.operator.app.store.GetProjectWorkDir(ctx, record.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("read session %d project: %w", id, err)
	}

	if !c.scope.coversRoot(dir, record.Attributes) {
		return nil, fmt.Errorf("session %d not found", id)
	}

	if record.ParentID != 0 {
		return nil, fmt.Errorf("session %d is not a root session", id)
	}

	return record, nil
}

func (c *appController) newest(ctx context.Context, id int64) (*sessionstore.SessionRecord, error) {
	chain, err := c.operator.app.store.ReplacementChain(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read root replacement chain: %w", err)
	}

	return c.root(ctx, chain[len(chain)-1])
}

func (c *appController) requireSend(ctx context.Context, id int64) error {
	if _, err := c.root(ctx, id); err != nil {
		return err
	}

	root, err := c.newest(ctx, id)
	if err != nil {
		return err
	}

	if len(c.scope) != 0 && controllerapi.OrchestratorMode(root.Attributes) {
		return fmt.Errorf("orchestrator mode is on for session #%d; a project-scoped app cannot send to it", root.ID)
	}

	return nil
}
