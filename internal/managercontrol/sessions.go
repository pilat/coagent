package managercontrol

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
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

	if err := s.environments.CheckFolder(ctx, filepath.Clean(data.WorkDir)); err != nil {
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

	message := sessionstore.TextOrFileName(data.Message, data.FilePaths...)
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
		sessionwire.ContextOverheadAttribute, "repo_root",
	} {
		if _, supplied := attrs[key]; supplied {
			return fmt.Errorf("%s attribute is reserved", key)
		}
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

	runs, err := s.recordRuns(ctx, records)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}

	infos := make([]controllerapi.SessionInfo, 0, len(records))
	for _, record := range records {
		if record.ParentID != 0 {
			continue
		}

		workDir, projectName := projects[record.ProjectID].WorkDir, projects[record.ProjectID].Name
		title, _ := record.Attributes[controllerapi.SessionAttributeTitle].(string)
		infos = append(infos, controllerapi.SessionInfo{
			ID: record.ID, Name: fmt.Sprintf("%s - %d", projectName, record.ID), Title: title,
			WorkDir: workDir, ProjectID: record.ProjectID, ProjectName: projectName,
			HasActiveLoop: s.backend.HasActiveLoop(record.ID), Model: record.Model,
			ReasoningLevel: record.ReasoningLevel, Status: string(record.Status),
			Attributes: record.Attributes, CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt,
			KilledAt: record.KilledAt, RunID: runs[record.ID],
			ProjectChat: projects[record.ProjectID].ChatSessionID == record.ID && record.KilledAt == nil &&
				record.Status != sessionwire.SessionStatusTerminating && record.Status != sessionwire.SessionStatusKilled,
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
	if row.Status == sessionwire.SessionStatusError {
		state = sessionevent.StateError
	}

	if admission, ok := s.backend.(admissionReader); ok && admission.WaitingForAdmission(row.ID) {
		return state, false
	}

	if row.BudgetFired {
		return state, true
	}

	if row.Status == sessionwire.SessionStatusSuspended || row.Status == sessionwire.SessionStatusStopping {
		return state, false
	}

	if row.Status == sessionwire.SessionStatusError {
		return state, !row.ErrorWake
	}

	return state, !row.PendingInput && !row.BackgroundWake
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
