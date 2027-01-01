package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/pilat/coagent/internal/controllerapi"
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type fakeController struct {
	controllerapi.PipelineController
	mu                sync.Mutex
	focus             int64
	boundChats        map[string]bool
	outputs           map[int64][]controllerapi.ChatOutput
	cursor            int64
	entered           bool
	spawnFavorites    []string
	spawnFavoritesErr error

	listSessions []controllerapi.SessionInfo
	listSkills   []controllerapi.ConfigSkillInfo
	skillsErr    error
	messageCalls []controllerapi.SessionMessageData
	uploadCalls  []uploadCall
	uploadErr    error
	titleCalls   []struct {
		id    int64
		title string
	}
	orchestrator        bool
	orchestratorChanged bool
	orchestratorErr     error
	orchestratorReads   []orchestratorRead
	orchestratorWrites  []orchestratorWrite

	createSessionCalls  []controllerapi.SessionCreateData
	createSessionErr    error
	createProjectCalls  []controllerapi.ProjectCreateData
	createProjectResult *controllerapi.ProjectCreateResultData
	createProjectErr    error
	recentProjects      []controllerapi.RecentProjectInfo
	recentProjectsErr   error

	listModels      []controllerapi.ConfigModelInfo
	listModelsCalls int
	setModelCalls   []controllerapi.SessionSetModelData
	setModelErr     error
}

type uploadCall struct {
	sessionID int64
	name      string
	content   []byte
}

type orchestratorRead struct {
	chat string
	id   int64
}

type orchestratorWrite struct {
	chat string
	id   int64
	on   bool
}

func (*fakeController) OpenProjectChat(context.Context, string) (int64, error) {
	return 0, errors.New("no chat of a project here")
}

func (f *fakeController) CreateSession(_ context.Context, data controllerapi.SessionCreateData) (int64, error) {
	f.createSessionCalls = append(f.createSessionCalls, data)
	if f.createSessionErr != nil {
		return 0, f.createSessionErr
	}

	id := int64(len(f.createSessionCalls))
	f.listSessions = append(f.listSessions, controllerapi.SessionInfo{
		ID: id, Name: fmt.Sprintf("project - %d", id), WorkDir: data.WorkDir,
	})
	return id, nil
}

func (f *fakeController) CreateProject(
	_ context.Context,
	data controllerapi.ProjectCreateData,
) (*controllerapi.ProjectCreateResultData, error) {
	f.createProjectCalls = append(f.createProjectCalls, data)

	if f.createProjectErr != nil {
		return nil, f.createProjectErr
	}

	if f.createProjectResult != nil {
		return f.createProjectResult, nil
	}

	return &controllerapi.ProjectCreateResultData{ID: 1, Name: data.Name, Path: "/root/" + data.Name}, nil
}

func (f *fakeController) ListRecentProjects(context.Context) (*controllerapi.ProjectListResultData, error) {
	if f.recentProjectsErr != nil {
		return nil, f.recentProjectsErr
	}

	return &controllerapi.ProjectListResultData{Projects: f.recentProjects}, nil
}

func (*fakeController) ListBoxes(context.Context) (*controllerapi.BoxListData, error) {
	return nil, errors.New("not used by the manager")
}

func (*fakeController) ListSecrets(context.Context) ([]controllerapi.SecretInfo, error) {
	return nil, errors.New("not used by the manager")
}

func (f *fakeController) ListSessions(context.Context) ([]controllerapi.SessionInfo, error) {
	return f.listSessions, nil
}

func (f *fakeController) SendSessionMessage(_ context.Context, data controllerapi.SessionMessageData) error {
	f.messageCalls = append(f.messageCalls, data)
	return nil
}

func (f *fakeController) UploadFile(_ context.Context, sessionID int64, name string, content []byte) (string, error) {
	f.uploadCalls = append(f.uploadCalls, uploadCall{sessionID: sessionID, name: name, content: content})
	if f.uploadErr != nil {
		return "", f.uploadErr
	}
	return "/uploaded/" + name, nil
}

func (f *fakeController) StopSession(context.Context, controllerapi.SessionStopData) (int64, error) {
	return 0, nil
}

func (f *fakeController) KillSession(context.Context, controllerapi.SessionKillData) (int64, error) {
	return 0, nil
}

func (f *fakeController) TurnOver(context.Context, int64) (int64, bool, error) {
	return 0, false, nil
}

func (f *fakeController) SetSessionModel(_ context.Context, data controllerapi.SessionSetModelData) error {
	f.setModelCalls = append(f.setModelCalls, data)
	return f.setModelErr
}

func (f *fakeController) SpawnFavorites(context.Context) ([]string, error) {
	return f.spawnFavorites, f.spawnFavoritesErr
}

func (f *fakeController) ListModels(context.Context) (*controllerapi.ConfigModelsResultData, error) {
	f.listModelsCalls++
	return &controllerapi.ConfigModelsResultData{Models: f.listModels}, nil
}

func (f *fakeController) ListSkills(
	context.Context,
	controllerapi.ConfigSkillsData,
) (*controllerapi.ConfigSkillsResultData, error) {
	return &controllerapi.ConfigSkillsResultData{Skills: f.listSkills}, f.skillsErr
}

func (f *fakeController) Subscribe() <-chan controllerapi.SessionNotification {
	ch := make(chan controllerapi.SessionNotification)
	close(ch)
	return ch
}

func (f *fakeController) Unsubscribe(ch <-chan controllerapi.SessionNotification) {}

func telegramResponse(req *http.Request, payload string) *http.Response {
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(payload)),
		Header:     make(http.Header),
		Request:    req,
	}

	return resp
}

func (f *fakeController) ChatFocus(context.Context, string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.focus, nil
}

func (f *fakeController) BindChat(_ context.Context, chatID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.boundChats == nil {
		f.boundChats = make(map[string]bool)
	}
	f.boundChats[chatID] = true
	return nil
}

func (f *fakeController) SetChatFocus(_ context.Context, _ string, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, session := range f.listSessions {
		if session.ID == id && session.KilledAt == nil && session.Status != "terminating" &&
			session.Status != "killed" {
			f.focus, f.cursor, f.entered = id, 0, false
			return nil
		}
	}
	return fmt.Errorf("#%d is not a live session", id)
}

func (f *fakeController) ResetChatFocus(_ context.Context, _ string, from int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.focus != from {
		return false, nil
	}
	f.focus, f.cursor, f.entered = 0, 0, false
	return true, nil
}

func (f *fakeController) ChatOutputs(
	_ context.Context,
	_ string,
	id, after int64,
	limit int,
) ([]controllerapi.ChatOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var rows []controllerapi.ChatOutput
	for _, row := range f.outputs[id] {
		if row.ID > after {
			row.Name = f.chatName(id)
			rows = append(rows, row)
			if len(rows) == limit {
				break
			}
		}
	}
	return rows, nil
}

func (f *fakeController) ChatCursor(context.Context, string) (int64, int64, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.focus, f.cursor, f.entered, nil
}

func (f *fakeController) ChatEntry(
	_ context.Context,
	_ string,
	id int64,
	limit int,
) ([]controllerapi.ChatOutput, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var rows []controllerapi.ChatOutput
	var newest int64
	for _, row := range f.outputs[id] {
		newest = max(newest, row.ID)
		if row.Type != controllerapi.OutputSessionOpened && row.Type != controllerapi.OutputSessionReplaced {
			row.Name = f.chatName(id)
			rows = append(rows, row)
		}
	}
	if len(rows) > limit {
		rows = rows[len(rows)-limit:]
	}
	return rows, newest, nil
}

func (f *fakeController) EnterChat(_ context.Context, _ string, id, newest int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.focus != id || f.entered {
		return false, nil
	}
	f.cursor, f.entered = newest, true
	return true, nil
}

func (f *fakeController) AdvanceChat(_ context.Context, _ string, id, outputID int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.focus != id || !f.entered || f.cursor >= outputID {
		return false, nil
	}
	f.cursor = outputID
	return true, nil
}

func (f *fakeController) ChatSessions(context.Context, string) ([]controllerapi.ChatSessionInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var rows []controllerapi.ChatSessionInfo
	for _, session := range f.listSessions {
		if session.KilledAt != nil || session.Status == "terminating" || session.Status == "killed" {
			continue
		}
		rows = append(rows, controllerapi.ChatSessionInfo{ID: session.ID, Name: session.Name})
	}
	return rows, nil
}

func (f *fakeController) ChatOutputsBefore(
	_ context.Context,
	id, before int64,
	limit int,
) ([]controllerapi.ChatOutput, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var rows []controllerapi.ChatOutput
	for _, row := range f.outputs[id] {
		if before <= 0 || row.ID < before {
			row.Name = f.chatName(id)
			rows = append(rows, row)
		}
	}
	more := len(rows) > limit
	if more {
		rows = rows[len(rows)-limit:]
	}
	return rows, more, nil
}

// The web-client reads below are not used by the Telegram manager.
func (f *fakeController) Subagents(context.Context, int64) ([]controllerapi.SubagentInfo, error) {
	return nil, nil
}

func (f *fakeController) ToolCall(context.Context, int64, string, int) (controllerapi.ToolCallDetail, error) {
	return controllerapi.ToolCallDetail{}, nil
}

func (f *fakeController) OutputFile(
	_ context.Context,
	_, outputID, _ int64,
	_ int,
) (controllerapi.OutputFileContent, error) {
	return controllerapi.OutputFileContent{}, fmt.Errorf("output %d has no file", outputID)
}

func (f *fakeController) SessionStatus(context.Context, int64) (controllerapi.SessionStatusInfo, error) {
	return controllerapi.SessionStatusInfo{}, nil
}

func (f *fakeController) BackgroundProcesses(
	context.Context,
	int64,
	string,
	int,
) ([]controllerapi.BackgroundProcessInfo, bool, error) {
	return nil, false, nil
}

func (f *fakeController) BackgroundProcessOutput(
	context.Context,
	int64,
	string,
	int,
) (controllerapi.BackgroundProcessOutput, error) {
	return controllerapi.BackgroundProcessOutput{}, nil
}

func (f *fakeController) SessionInputs(
	context.Context, int64, int64, int,
) ([]controllerapi.SessionInputInfo, bool, error) {
	return nil, false, nil
}

func (f *fakeController) SubagentMessages(
	context.Context, int64, int64, int,
) ([]controllerapi.SubagentMessageInfo, bool, error) {
	return nil, false, nil
}

func (f *fakeController) SessionKilled(_ context.Context, id int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, session := range f.listSessions {
		if session.ID == id {
			return session.KilledAt != nil, nil
		}
	}
	return false, nil
}

func (f *fakeController) SetSessionTitle(_ context.Context, _ string, id int64, title string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.titleCalls = append(f.titleCalls, struct {
		id    int64
		title string
	}{id, title})
	return nil
}

func (f *fakeController) Orchestrator(_ context.Context, chat string, id int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.orchestratorReads = append(f.orchestratorReads, orchestratorRead{chat, id})
	return f.orchestrator, f.orchestratorErr
}

func (f *fakeController) SetOrchestrator(_ context.Context, chat string, id int64, on bool) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.orchestratorWrites = append(f.orchestratorWrites, orchestratorWrite{chat, id, on})
	return f.orchestratorChanged, f.orchestratorErr
}

func harnessResponse(req *http.Request, payload string) *http.Response {
	return telegramResponse(req, payload)
}

func (f *fakeController) chatName(id int64) string {
	for _, session := range f.listSessions {
		if session.ID == id {
			return session.Name
		}
	}
	return ""
}
