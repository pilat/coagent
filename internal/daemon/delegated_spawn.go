package daemon

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
)

// SpawnForApp creates an empty root under the app's delegated authority.
func (s *Service) SpawnForApp(ctx context.Context, app, workDir, requestedModel string) (int64, error) {
	h := delegatedHost{s: s}

	model, err := h.spawnModel(requestedModel)
	if err != nil {
		return 0, err
	}

	if free := s.runners.freeSlots(); free < spawnHeadroom {
		const full = "daemon is near its session capacity (%d of %d running); try again after some sessions finish"

		return 0, fmt.Errorf(full, maxTotal-free, maxTotal)
	}

	projectID, err := h.spawnProjectID(ctx, workDir)
	if err != nil {
		return 0, err
	}

	create, err := s.newRoot(ctx, projectID, model)
	if err != nil {
		return 0, err
	}

	create.Attributes = map[string]any{controllerapi.SessionAttributeSpawnedByApp: app}

	record, _, err := s.store.CreateRoot(ctx, create)
	if err != nil {
		return 0, fmt.Errorf("create app root: %w", err)
	}

	return record.ID, nil
}

func (h delegatedHost) spawnModel(requested string) (string, error) {
	if requested == "" {
		return h.s.models.defaultModel, nil
	}

	if h.s.models.candidate(requested) {
		return requested, nil
	}

	var ids []string
	for _, model := range h.s.models.candidates {
		ids = append(ids, model.ID)
	}

	if len(ids) == 0 {
		return "", fmt.Errorf(
			"model %q is not an advertised tagged candidate; no tagged models are configured, so omit model for the daemon's default model",
			requested,
		)
	}

	return "", fmt.Errorf(
		"model %q is not an advertised tagged candidate; choose one of: %s, or omit model for the daemon's default model",
		requested,
		strings.Join(ids, ", "),
	)
}

func (h delegatedHost) spawnProjectID(ctx context.Context, workDir string) (int64, error) {
	projects, err := h.s.store.ListProjects(ctx)
	if err != nil {
		return 0, fmt.Errorf("list spawn projects: %w", err)
	}

	for _, project := range projects {
		if project.Hidden || project.WorkDir != workDir {
			continue
		}

		switch err := h.s.environments.CheckFolder(ctx, workDir); {
		case errors.Is(err, environment.ErrFolderMissing):
			return 0, fmt.Errorf(
				"project %q directory is missing: %s; open an existing project instead", workDir, workDir)
		case errors.Is(err, environment.ErrNotFolder):
			return 0, fmt.Errorf(
				"project %q path is not a directory: %s; open a project directory instead", workDir, workDir)
		case err != nil:
			return 0, fmt.Errorf("inspect project directory: %w", errors.Unwrap(err))
		default:
			return project.ID, nil
		}
	}

	return 0, fmt.Errorf("no project at %q", workDir)
}
