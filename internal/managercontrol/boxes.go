package managercontrol

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/sessionstore"
)

func (c *controller) CreateBox(ctx context.Context, workDir string, replace bool) error {
	projectID, err := c.app.registeredProject(ctx, workDir)
	if err != nil {
		return c.boxRefusal(err)
	}

	if replace {
		err = c.app.backend.ReplaceBox(ctx, projectID)
	} else {
		err = c.app.environments.CreateBox(ctx, projectID, workDir)
	}

	return c.boxRefusal(err)
}

func (c *controller) RemoveBox(ctx context.Context, workDir string, withHome bool) error {
	projectID, err := c.app.registeredProject(ctx, workDir)
	if err != nil {
		return c.boxRefusal(err)
	}

	err = c.app.backend.RemoveBox(ctx, projectID, withHome)

	return c.boxRefusal(err)
}

func (c *controller) boxRefusal(err error) error {
	if err == nil {
		return nil
	}

	return errors.New(c.app.configuration.Mask(err.Error()))
}

// registeredProject never registers a folder: a box belongs to a project that exists already.
func (s *service) registeredProject(ctx context.Context, workDir string) (int64, error) {
	projects, err := s.store.ListProjects(ctx)
	if err != nil {
		return 0, fmt.Errorf("list projects: %w", err)
	}

	i := slices.IndexFunc(projects, func(project sessionstore.ProjectRow) bool { return project.WorkDir == workDir })
	if i < 0 {
		return 0, errors.New("no project at this folder")
	}

	return projects[i].ID, nil
}
