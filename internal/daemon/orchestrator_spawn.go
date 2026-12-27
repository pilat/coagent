package daemon

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (h orchestratorHost) SpawnSession(
	ctx context.Context,
	callerID int64,
	request orchestrator.SpawnRequest,
) (int64, string, error) {
	caller, err := h.caller(ctx, callerID)
	if err != nil {
		return 0, "", err
	}

	return h.spawn(ctx, delegate{root: caller}, request)
}

func (h orchestratorHost) spawn(
	ctx context.Context, from delegate, request orchestrator.SpawnRequest,
) (int64, string, error) {
	if request.Worktree != "" {
		return 0, "", fmt.Errorf(
			"%w; call spawn_session again without worktree, and the new session works in the project's own folder; "+
				"a folder made with git becomes a project only once the operator registers it, for example by opening a session in it",
			controllerapi.ErrWorktreeCreation,
		)
	}

	var err error

	request.Model, request.Effort, err = h.modelChoice(request.Model, request.Effort)
	if err != nil {
		return 0, "", err
	}

	if free := h.s.runners.freeSlots(); free < spawnHeadroom {
		const full = "daemon is near its session capacity (%d of %d running); try again after some sessions finish"

		return 0, "", fmt.Errorf(full, maxTotal-free, maxTotal)
	}

	selected, err := h.project(ctx, from, request.Project)
	if err != nil {
		return 0, "", err
	}

	sender, err := h.provenance(ctx, from)
	if err != nil {
		return 0, "", err
	}

	attrs := make(map[string]any)
	var watcher int64

	if from.root != nil {
		attrs[controllerapi.SessionAttributeSpawnedBy] = from.root.ID
		watcher = from.root.ID
	} else {
		attrs[controllerapi.SessionAttributeSpawnedByApp] = from.app
	}

	if title := controllerapi.SessionTitleFromInput(request.Prompt); title != "" {
		attrs[controllerapi.SessionAttributeTitle] = title
	}

	record, _, err := h.s.store.CreateRoot(ctx, sessionstore.RootCreate{
		ProjectID: selected.ID, Name: selected.Name, WorkDir: selected.WorkDir,
		Model: request.Model, ReasoningLevel: request.Effort, Attributes: attrs,
		Input: sessionstore.Input{
			Source: sessionwire.InputSourceAgent, Content: request.Prompt, Attributes: sender,
		},
		Watcher: watcher,
	})
	if err != nil {
		return 0, "", fmt.Errorf("create manager root: %w", err)
	}

	return record.ID, selected.Name, nil
}

// modelChoice settles the new root's model and reasoning effort before anything is created.
func (h orchestratorHost) modelChoice(requested, effort string) (string, string, error) {
	model, err := h.spawnModel(requested)
	if err != nil {
		return "", "", err
	}

	level, err := h.s.models.effort(model, effort, "")
	if err != nil {
		return "", "", err
	}

	return model, level, nil
}

func (h orchestratorHost) spawnModel(requested string) (string, error) {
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

func (h orchestratorHost) project(
	ctx context.Context,
	from delegate,
	selection string,
) (sessionstore.ProjectRow, error) {
	projects, err := h.s.store.ListProjects(ctx)
	if err != nil {
		return sessionstore.ProjectRow{}, fmt.Errorf("list spawn projects: %w", err)
	}

	var (
		matches  []sessionstore.ProjectRow
		known    []string
		rejected error
	)

	for _, project := range projects {
		if project.Hidden {
			continue
		}

		selected := project.WorkDir == selection || (from.root != nil && strings.EqualFold(project.Name, selection))
		if err := h.projectRefusal(ctx, project, selection); err != nil {
			if selected {
				rejected = err
			}

			continue
		}

		known = append(known, project.Name)
		if selected {
			matches = append(matches, project)
		}
	}

	if len(matches) == 1 {
		return matches[0], nil
	}

	if len(matches) > 1 {
		if from.root == nil {
			return sessionstore.ProjectRow{}, fmt.Errorf("no project at %q", selection)
		}

		directories := make([]string, 0, len(matches))
		for _, project := range matches {
			directories = append(directories, project.WorkDir)
		}

		slices.Sort(directories)

		return sessionstore.ProjectRow{}, fmt.Errorf(
			"project name %q is ambiguous; use one of: %s", selection, strings.Join(directories, ", "))
	}

	if rejected != nil {
		return sessionstore.ProjectRow{}, rejected
	}

	if from.root == nil {
		return sessionstore.ProjectRow{}, fmt.Errorf("no project at %q", selection)
	}

	slices.Sort(known)

	return sessionstore.ProjectRow{}, fmt.Errorf(
		"no project named %q; known projects: %s", selection, strings.Join(known[:min(20, len(known))], ", "))
}

func (h orchestratorHost) projectRefusal(ctx context.Context, project sessionstore.ProjectRow, selection string) error {
	err := h.s.environments.CheckFolder(ctx, project.WorkDir)
	if errors.Is(err, environment.ErrFolderMissing) {
		return fmt.Errorf(
			"project %q directory is missing: %s; open an existing project instead", selection, project.WorkDir)
	}

	if errors.Is(err, environment.ErrNotFolder) {
		return fmt.Errorf(
			"project %q path is not a directory: %s; open a project directory instead", selection, project.WorkDir)
	}

	if err != nil {
		return fmt.Errorf("inspect project directory: %w", errors.Unwrap(err))
	}

	return nil
}
