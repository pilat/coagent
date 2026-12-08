package managercontrol

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/projectpath"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionstore"
)

// admissionReader is the daemon's optional view of runners waiting for a run slot.
type admissionReader interface {
	WaitingForAdmission(int64) bool
}

func (s *service) createSession(
	ctx context.Context,
	managerID string,
	data controllerapi.SessionCreateData,
) (int64, error) {
	if err := requireManagerIdentity(managerID); err != nil {
		return 0, err
	}

	if err := reservedAttributes(data.Attributes); err != nil {
		return 0, err
	}

	if err := projectpath.RequireDirectory(filepath.Clean(data.WorkDir)); err != nil {
		return 0, fmt.Errorf("%w", err)
	}

	projectID, err := s.resolveSessionProject(ctx, data.WorkDir)
	if err != nil {
		return 0, fmt.Errorf("resolve project: %w", err)
	}

	data.Attributes = maps.Clone(data.Attributes)
	if data.Attributes == nil {
		data.Attributes = make(map[string]any)
	}

	sessionID, err := s.backend.CreateSession(
		ctx,
		projectID,
		data.WorktreeName,
		data.Prompt,
		data.Model,
		data.Attributes,
	)
	if err != nil {
		// The daemon's text is the refusal shown to the caller.
		return 0, fmt.Errorf("%w", err)
	}

	if data.Prompt != "" {
		s.publishInputReceived(sessionID, data.Prompt, "user")
	}

	return sessionID, nil
}

func (s *service) sendSessionMessage(
	ctx context.Context,
	managerID string,
	data controllerapi.SessionMessageData,
) (int64, error) {
	if err := requireManagerIdentity(managerID); err != nil {
		return 0, err
	}

	if _, err := s.requireRoot(ctx, data.SessionID); err != nil {
		return 0, err
	}

	acceptedID, err := s.backend.SendToSessionResolved(
		ctx,
		data.SessionID,
		data.Message,
		authorKey(managerID, data.IdempotencyKey),
		data.FilePaths,
	)
	if err != nil {
		return 0, fmt.Errorf("send resolved session message: %w", err)
	}

	message := data.Message
	if message == "" && len(data.FilePaths) > 0 {
		message = filepath.Base(data.FilePaths[0])
	}

	if message != "" {
		s.publishInputReceived(acceptedID, message, "user")
	}

	return acceptedID, nil
}

func authorKey(author, key string) string {
	if key == "" {
		return ""
	}

	return author + ":" + key
}

func reservedAttributes(attrs map[string]any) error {
	for _, key := range []string{
		controllerapi.SessionAttributeOrchestrator, controllerapi.SessionAttributeSpawnedBy,
		controllerapi.SessionAttributeSpawnedByApp, controllerapi.SessionAttributeTitle,
		sessionstore.ContextOverheadAttribute,
	} {
		if _, supplied := attrs[key]; supplied {
			return fmt.Errorf("%s attribute is reserved", key)
		}
	}

	if _, supplied := attrs["repo_root"]; supplied {
		return errors.New("repo_root attribute is reserved for created worktrees")
	}

	if _, supplied := attrs[controllerapi.SessionAttributeWorktreeOrigin]; supplied {
		return errors.New("worktree origin is reserved for created worktrees")
	}

	return nil
}

func (s *service) listSessions(
	ctx context.Context,
	managerID string,
) ([]controllerapi.SessionInfo, error) {
	if err := requireManagerIdentity(managerID); err != nil {
		return nil, err
	}

	records, err := s.store.ListSessions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list sessions: list sessions: %w", err)
	}

	projectRows, err := s.store.ListProjects(ctx)
	if err != nil {
		return nil, fmt.Errorf("list sessions: list projects: %w", err)
	}

	projects := make(map[int64]sessionstore.ProjectRow, len(projectRows))
	for _, project := range projectRows {
		projects[project.ID] = project
	}

	infos := make([]controllerapi.SessionInfo, 0, len(records))
	for _, record := range records {
		if record.ParentID != 0 {
			continue
		}

		workDir, projectName := projects[record.ProjectID].WorkDir, projects[record.ProjectID].Name
		infos = append(infos, controllerapi.SessionInfo{
			ID: record.ID, Name: fmt.Sprintf("%s - %d", projectName, record.ID),
			WorkDir: workDir, ProjectID: record.ProjectID, ProjectName: projectName,
			HasActiveLoop: s.backend.HasActiveLoop(record.ID), Model: record.Model,
			ReasoningLevel: record.ReasoningLevel, Status: string(record.Status),
			Attributes: record.Attributes, UpdatedAt: record.UpdatedAt, KilledAt: record.KilledAt,
		})
	}

	return infos, nil
}

func (s *service) setSessionModel(
	ctx context.Context,
	managerID string,
	data controllerapi.SessionSetModelData,
) error {
	if err := requireManagerIdentity(managerID); err != nil {
		return err
	}

	if _, err := s.requireRoot(ctx, data.SessionID); err != nil {
		return err
	}

	if err := s.backend.SetModel(ctx, data.SessionID, data.Model, data.ReasoningLevel); err != nil {
		return fmt.Errorf("set session model: %w", err)
	}

	return nil
}

func (s *service) subscribe(managerID string) <-chan controllerapi.SessionNotification {
	if managerID == "" {
		return make(chan controllerapi.SessionNotification)
	}

	return s.bus.SubscribeRoots()
}

func (s *service) publishInputReceived(sessionID int64, message, source string) {
	s.backend.NotifySession(sessionID, sessionevent.Notification{
		Type: sessionevent.NotifyInputReceived, Message: message, Source: source,
	})
}

// runtimeState derives a listed root's runtime state and turn outcome the way TurnOver does,
// from the listing row plus runner state, without a read per root.
func (s *service) runtimeState(row sessionstore.ChatSession) (sessionevent.State, bool) {
	if s.backend.HasActiveLoop(row.ID) {
		return sessionevent.StateRunning, false
	}

	state := sessionevent.StateIdle
	if row.Status == sessionstore.SessionStatusError {
		state = sessionevent.StateError
	}

	if admission, ok := s.backend.(admissionReader); ok && admission.WaitingForAdmission(row.ID) {
		return state, false
	}

	if row.BudgetFired {
		return state, true
	}

	if row.Status == sessionstore.SessionStatusSuspended || row.Status == sessionstore.SessionStatusStopping {
		return state, false
	}

	if row.Status == sessionstore.SessionStatusError {
		return state, !row.ErrorWake
	}

	return state, !row.PendingInput && !row.BackgroundWake
}

func (s *service) projectNamesByDir(ctx context.Context) (map[string]string, error) {
	projects, err := s.store.ListProjects(ctx)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}

	names := make(map[string]string, len(projects))
	for _, project := range projects {
		names[project.WorkDir] = project.Name
	}

	return names, nil
}

// contextWindows maps configured model ids to their catalog context windows.
func (s *service) contextWindows(ctx context.Context) map[string]int {
	windows := map[string]int{}
	if s.discovery == nil {
		return windows
	}

	result, err := s.discovery.ListModels(ctx)
	if err != nil || result == nil {
		return windows
	}

	for _, model := range result.Models {
		windows[model.ID] = model.ContextWindow
	}

	return windows
}

// listedProject lists a coagent-created worktree root under the project registered at its repository, or under
// its own project when none is, and names the worktree.
func listedProject(row sessionstore.ChatSession, projectsByDir map[string]string) (string, string, string) {
	repo := controllerapi.WorktreeRepoRoot(row.Attributes)
	if repo == "" {
		return row.ProjectName, row.WorkDir, ""
	}

	project, ok := projectsByDir[repo]
	if !ok {
		project = row.ProjectName
		repo = row.WorkDir
	}

	return project, repo, filepath.Base(row.WorkDir)
}
