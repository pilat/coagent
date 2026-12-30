package managercontrol

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionstore"
)

func (s *service) createProject(
	ctx context.Context,
	data controllerapi.ProjectCreateData,
) (*controllerapi.ProjectCreateResultData, error) {
	var (
		created environment.Environment
		err     error
	)

	if data.WorkDir != "" {
		created, err = s.existingFolder(ctx, data)
	} else if data.Temporary {
		created, err = s.environments.CreateTemporaryProject(ctx, data.Name)
	} else {
		created, err = s.environments.CreateProject(ctx, data.Name)
	}

	if err != nil {
		return nil, fmt.Errorf("create project: %w", err)
	}

	projectID, err := s.store.GetOrCreateProject(ctx, created.WorkDir)
	if err != nil {
		return nil, fmt.Errorf("create project: resolve project: %w", err)
	}

	return &controllerapi.ProjectCreateResultData{
		ID:   projectID,
		Name: created.Name,
		Path: created.WorkDir,
	}, nil
}

// existingFolder takes the operator's own folder as it is; nothing in it is read or changed.
func (s *service) existingFolder(
	ctx context.Context,
	data controllerapi.ProjectCreateData,
) (environment.Environment, error) {
	if !filepath.IsAbs(data.WorkDir) {
		return environment.Environment{}, errors.New("work_dir must be an absolute path")
	}

	if data.Name != "" || data.Temporary {
		return environment.Environment{}, errors.New(
			"a project in an existing folder takes neither a name nor temporary",
		)
	}

	workDir := filepath.Clean(data.WorkDir)
	if err := s.environments.CheckFolder(ctx, workDir); err != nil {
		return environment.Environment{}, fmt.Errorf("check folder: %w", err)
	}

	return environment.Environment{WorkDir: workDir, Name: filepath.Base(workDir)}, nil
}

// resolveSessionProject resolves the registered project a session runs in.
func (s *service) resolveSessionProject(ctx context.Context, workDir string) (int64, error) {
	projectID, err := s.store.GetOrCreateProject(ctx, workDir)
	if err != nil {
		return 0, fmt.Errorf("get project: resolve project: %w", err)
	}

	return projectID, nil
}

func (c *appController) requireProject(ctx context.Context, dir string) error {
	projects, err := c.operator.app.store.ListProjects(ctx)
	if err != nil {
		return fmt.Errorf("list app projects: %w", err)
	}

	if !slices.ContainsFunc(projects, func(project sessionstore.ProjectRow) bool {
		return !project.Hidden && project.WorkDir == dir
	}) {
		return fmt.Errorf("no project at %q", dir)
	}

	return nil
}
