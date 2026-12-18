package managercontrol

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

var _ controllerapi.ChatFocusController = (*controller)(nil)

func (c *controller) BindChat(ctx context.Context, chatID string) error {
	if err := requireManagerIdentity(c.managerID); err != nil {
		return err
	}

	if err := c.app.store.BindChat(ctx, c.managerID, chatID); err != nil {
		return fmt.Errorf("bind manager chat: %w", err)
	}

	return nil
}

func (c *controller) ChatFocus(ctx context.Context, chatID string) (int64, error) {
	if err := requireManagerIdentity(c.managerID); err != nil {
		return 0, err
	}

	focus, err := c.app.store.ChatFocus(ctx, c.managerID, chatID)
	if err != nil {
		return 0, fmt.Errorf("read chat focus: %w", err)
	}

	return focus, nil
}

func (c *controller) SetChatFocus(ctx context.Context, chatID string, sessionID int64) error {
	if err := requireManagerIdentity(c.managerID); err != nil {
		return err
	}

	if sessionID <= 0 {
		return fmt.Errorf("#%d is not a live session", sessionID)
	}

	//nolint:wrapcheck // Rejections are the exact user-visible response.
	return c.app.store.SetChatFocus(ctx, c.managerID, chatID, sessionID)
}

func (c *controller) ResetChatFocus(ctx context.Context, chatID string, from int64) (bool, error) {
	record, err := c.chatSession(ctx, from)
	if err != nil {
		return false, err
	}

	reset, err := c.app.store.ResetChatFocus(ctx, c.managerID, chatID, record.ID)
	if err != nil {
		return false, fmt.Errorf("reset chat focus: %w", err)
	}

	return reset, nil
}

func (c *controller) SetSessionTitle(ctx context.Context, _ string, sessionID int64, raw string) error {
	if err := requireManagerIdentity(c.managerID); err != nil {
		return err
	}

	if sessionID <= 0 {
		return fmt.Errorf("#%d is not a live session", sessionID)
	}

	title, ok := controllerapi.NormalizeSessionTitle(raw)
	if !ok {
		return errors.New("title must be one line of 1-80 characters")
	}

	//nolint:wrapcheck // Rejections are the exact user-visible response.
	return c.app.store.SetSessionTitle(ctx, sessionID, title)
}

func (c *controller) ChatOutputs(
	ctx context.Context,
	chatID string,
	sessionID, after int64,
	limit int,
) ([]controllerapi.ChatOutput, error) {
	record, err := c.chatSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	rows, err := c.app.store.ChatOutputs(ctx, record.ID, after, limit)
	if err != nil {
		return nil, fmt.Errorf("read chat outputs: %w", err)
	}

	outputs, err := c.chatOutputs(ctx, record, rows)
	if err != nil {
		return nil, err
	}

	return outputs, nil
}

func (c *controller) ChatSessions(ctx context.Context, _ string) ([]controllerapi.ChatSessionInfo, error) {
	if err := requireManagerIdentity(c.managerID); err != nil {
		return nil, err
	}

	rows, err := c.app.store.ChatSessions(ctx)
	if err != nil {
		return nil, fmt.Errorf("read chat sessions: %w", err)
	}

	repoProjects, err := c.app.projectNamesByDir(ctx)
	if err != nil {
		return nil, fmt.Errorf("read chat sessions: %w", err)
	}

	windows := c.app.contextWindows(ctx)

	sessions := make([]controllerapi.ChatSessionInfo, 0, len(rows))
	for _, row := range rows {
		state, over := c.app.runtimeState(row)
		project, projectDir, worktree := listedProject(row, repoProjects)
		info := controllerapi.ChatSessionInfo{
			ID: row.ID, Name: row.Name, Scheduled: row.Scheduled, ProjectName: project, Title: row.Title,
			WorkDir: row.WorkDir, Model: row.Model, ReasoningLevel: row.ReasoningLevel, Status: string(row.Status),
			Orchestrator: row.Orchestrator, Attributes: row.Attributes, Activity: row.Activity,
			State: state, TurnOver: over, ContextTokens: row.ContextTokens, ContextWindow: windows[row.Model],
			Temporary: c.app.discovery.IsTemporary(row.WorkDir), WorktreeName: worktree, ProjectWorkDir: projectDir,
		}

		if row.Latest != nil {
			latest := chatOutput(&sessionwire.SessionRecord{ID: row.ID}, *row.Latest)
			info.Latest = &latest
		}

		if row.LastAsk != nil {
			ask := sessionInputInfo(*row.LastAsk)
			info.LastAskSender, info.LastAskSenderSessionID = ask.Sender, ask.SenderSessionID
		}

		sessions = append(sessions, info)
	}

	return sessions, nil
}

func (c *controller) ChatOutputsBefore(
	ctx context.Context,
	sessionID, before int64,
	limit int,
) ([]controllerapi.ChatOutput, bool, error) {
	record, err := c.chatSession(ctx, sessionID)
	if err != nil {
		return nil, false, err
	}

	rows, more, err := c.app.store.ChatOutputsBefore(ctx, record.ID, before, limit)
	if err != nil {
		return nil, false, fmt.Errorf("read older chat outputs: %w", err)
	}

	outputs, err := c.chatOutputs(ctx, record, rows)
	if err != nil {
		return nil, false, err
	}

	return outputs, more, nil
}

func (c *controller) SessionKilled(ctx context.Context, sessionID int64) (bool, error) {
	record, err := c.chatSession(ctx, sessionID)
	if err != nil {
		return false, err
	}

	return record.KilledAt != nil, nil
}

func (c *controller) Subagents(ctx context.Context, rootID int64) ([]controllerapi.SubagentInfo, error) {
	record, err := c.chatSession(ctx, rootID)
	if err != nil {
		return nil, err
	}

	nodes, err := c.app.store.SubagentTree(ctx, record.ID)
	if err != nil {
		return nil, fmt.Errorf("read subagents: %w", err)
	}

	workDir, err := c.app.store.GetProjectWorkDir(ctx, record.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("read subagents project: %w", err)
	}

	waiting := func(int64) bool { return false }
	if admission, ok := c.app.backend.(admissionReader); ok {
		waiting = admission.WaitingForAdmission
	}

	subagents := make([]controllerapi.SubagentInfo, 0, len(nodes))
	for _, node := range nodes {
		info := subagentInfo(node, waiting(node.SessionID))
		// Masked before its whitespace is collapsed, as the tool trail does.
		description, _ := c.app.backend.ClientText(node.Description, clientTextRunes)
		info.Description = strings.Join(strings.Fields(description), " ")

		info.ResultPreview, _ = c.app.backend.ClientText(node.ResultPreview, clientResultPreviewRunes)

		if calls := c.app.backend.TrailCalls([]byte(node.LatestToolCalls), workDir); len(calls) > 0 {
			info.LatestToolCall = &calls[len(calls)-1]
		}

		subagents = append(subagents, info)
	}

	return subagents, nil
}

func (c *controller) SubagentMessages(
	ctx context.Context,
	subagentID, before int64,
	limit int,
) ([]controllerapi.SubagentMessageInfo, bool, error) {
	child, err := c.app.subagentRecord(ctx, subagentID)
	if err != nil {
		return nil, false, err
	}

	record, err := c.chatSession(ctx, child.RootID)
	if err != nil {
		return nil, false, err
	}

	workDir, err := c.app.store.GetProjectWorkDir(ctx, record.ProjectID)
	if err != nil {
		return nil, false, fmt.Errorf("read subagent project: %w", err)
	}

	rows, more, err := c.app.store.SubagentMessages(ctx, child.ID, before, limit)
	if err != nil {
		return nil, false, fmt.Errorf("read subagent messages: %w", err)
	}

	messages := make([]controllerapi.SubagentMessageInfo, 0, len(rows))
	for _, row := range rows {
		messages = append(messages, c.subagentMessage(row, workDir))
	}

	return messages, more, nil
}

func (c *controller) subagentMessage(
	row sessionstore.SubagentMessage,
	workDir string,
) controllerapi.SubagentMessageInfo {
	msg := controllerapi.SubagentMessageInfo{
		ID: row.ID, CreatedAt: row.CreatedAt, Role: row.Role, Text: row.Content,
		ToolName: row.ToolName, ToolCallID: row.ToolCallID, ToolError: row.ToolError, Reasoning: row.Reasoning,
		Compacted: row.Compacted, Round: row.Round,
	}

	switch row.Role {
	case controllerapi.MessageRoleAssistant:
		msg.ToolCalls = c.stepCalls(row.StepCalls, workDir)
	case controllerapi.MessageRoleUser:
		if text, ok := c.app.backend.CompactionSummary(row.Content); ok {
			msg.Role, msg.Text = controllerapi.MessageRoleSummary, text
		}
	}

	msg.Text, msg.Clipped = c.subagentText(row.Role, msg.Text)

	return msg
}

func (c *controller) SessionStatus(ctx context.Context, rootID int64) (controllerapi.SessionStatusInfo, error) {
	record, err := c.chatSession(ctx, rootID)
	if err != nil {
		return controllerapi.SessionStatusInfo{}, err
	}

	status, err := c.app.backend.SessionStatus(ctx, record.ID)
	if err != nil {
		return controllerapi.SessionStatusInfo{}, fmt.Errorf("read session status: %w", err)
	}

	return status, nil
}

func (c *controller) SessionInputs(
	ctx context.Context,
	rootID, before int64,
	limit int,
) ([]controllerapi.SessionInputInfo, bool, error) {
	record, err := c.chatSession(ctx, rootID)
	if err != nil {
		return nil, false, err
	}

	rows, more, err := c.app.store.SessionInputs(ctx, record.ID, before, limit)
	if err != nil {
		return nil, false, fmt.Errorf("read session inputs: %w", err)
	}

	inputs := make([]controllerapi.SessionInputInfo, 0, len(rows))
	for _, row := range rows {
		inputs = append(inputs, sessionInputInfo(row))
	}

	return inputs, more, nil
}

func (c *controller) ChatCursor(ctx context.Context, chatID string) (int64, int64, bool, error) {
	if err := requireManagerIdentity(c.managerID); err != nil {
		return 0, 0, false, err
	}

	session, cursor, entered, err := c.app.store.ChatCursor(ctx, c.managerID, chatID)
	if err != nil {
		return 0, 0, false, fmt.Errorf("read chat cursor: %w", err)
	}

	if session != 0 {
		if _, err := c.chatSession(ctx, session); err != nil {
			return 0, 0, false, err
		}
	}

	return session, cursor, entered, nil
}

func (c *controller) ChatEntry(
	ctx context.Context,
	chatID string,
	sessionID int64,
	limit int,
) ([]controllerapi.ChatOutput, int64, error) {
	record, err := c.chatSession(ctx, sessionID)
	if err != nil {
		return nil, 0, err
	}

	rows, newest, err := c.app.store.ChatEntry(ctx, record.ID, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("read chat entry: %w", err)
	}

	outputs, err := c.chatOutputs(ctx, record, rows)
	if err != nil {
		return nil, 0, err
	}

	return outputs, newest, nil
}

func (c *controller) EnterChat(ctx context.Context, chatID string, sessionID, newest int64) (bool, error) {
	record, err := c.chatSession(ctx, sessionID)
	if err != nil {
		return false, err
	}

	entered, err := c.app.store.EnterChat(ctx, c.managerID, chatID, record.ID, newest)
	if err != nil {
		return false, fmt.Errorf("enter manager chat: %w", err)
	}

	return entered, nil
}

func (c *controller) AdvanceChat(ctx context.Context, chatID string, sessionID, id int64) (bool, error) {
	record, err := c.chatSession(ctx, sessionID)
	if err != nil {
		return false, err
	}

	advanced, err := c.app.store.AdvanceChat(ctx, c.managerID, chatID, record.ID, id)
	if err != nil {
		return false, fmt.Errorf("advance manager chat: %w", err)
	}

	return advanced, nil
}

func (c *controller) Orchestrator(ctx context.Context, _ string, id int64) (bool, error) {
	if err := requireManagerIdentity(c.managerID); err != nil {
		return false, err
	}

	on, err := c.app.store.OrchestratorMode(ctx, id)
	if err != nil {
		return false, fmt.Errorf("%w", err)
	}

	return on, nil
}

func (c *controller) SetOrchestrator(ctx context.Context, _ string, id int64, on bool) (bool, error) {
	if err := requireManagerIdentity(c.managerID); err != nil {
		return false, err
	}

	changed, err := c.app.store.SetOrchestrator(ctx, id, on)
	if err != nil {
		return false, fmt.Errorf("%w", err)
	}

	return changed, nil
}

func (c *controller) chatSession(ctx context.Context, sessionID int64) (*sessionwire.SessionRecord, error) {
	if err := requireManagerIdentity(c.managerID); err != nil {
		return nil, err
	}

	if sessionID <= 0 {
		return nil, fmt.Errorf("#%d is not a live session", sessionID)
	}

	return c.app.requireRoot(ctx, sessionID)
}

func chatOutput(record *sessionwire.SessionRecord, row sessionstore.ChatOutput) controllerapi.ChatOutput {
	output := controllerapi.ChatOutput{
		ID: row.ID, SessionID: record.ID, Name: row.Name, Type: string(row.Type), Content: row.Content,
		CreatedAt: row.CreatedAt, Kind: row.Kind, SignalSessionID: row.SignalTargetID, InputID: row.InputID,
	}

	if row.File != nil {
		output.File = &controllerapi.FileInfo{Path: row.File.Path, Size: row.File.Size}
	}

	return output
}

func subagentInfo(node sessionstore.SubagentNode, queued bool) controllerapi.SubagentInfo {
	info := controllerapi.SubagentInfo{
		SessionID: node.SessionID, ParentID: node.ParentID, Depth: node.Depth, Description: node.Description,
		AgentType: node.AgentType, Model: node.Model, State: subagentState(node, queued), Background: !node.Blocking,
		CreatedAt: node.CreatedAt, ResultPreview: node.ResultPreview,
		TaskCallID: node.TaskCallID,
		Rounds:     make([]controllerapi.SubagentRound, 0, len(node.Rounds)),
	}

	for _, round := range node.Rounds {
		info.Rounds = append(info.Rounds, controllerapi.SubagentRound{
			Seq: round.Seq, Background: !round.Blocking, Reconstructed: round.Backfilled, Start: round.StartKind,
			StartedAt: round.StartedAt, FromSessionID: round.FromSessionID, FromOutputID: round.FromOutputID,
			FromRound: round.FromRound, End: round.EndState, Incomplete: round.Outcome == "incomplete",
			EndedAt: round.EndedAt, DeliveredAt: round.DeliveredAt, ToOutputID: round.ToOutputID,
			ToRound: round.ToRound,
		})
	}

	return info
}

// subagentState mirrors sessionwire.SubagentState link values.
// "spawned" is round 1's active state; queued is the runner's admission wait, not a link state.
func subagentState(node sessionstore.SubagentNode, queued bool) string {
	state := sessionwire.SubagentState(node.LinkState)
	if node.Killed && state != sessionwire.SubagentStateCompleted && state != sessionwire.SubagentStateError {
		return controllerapi.SubagentKilled
	}

	switch state {
	case sessionwire.SubagentStateSpawned, sessionwire.SubagentStateRunning:
		if queued {
			return controllerapi.SubagentQueued
		}

		return controllerapi.SubagentRunning
	case sessionwire.SubagentStateCompleted:
		return controllerapi.SubagentCompleted
	case sessionwire.SubagentStateError:
		return controllerapi.SubagentFailed
	case sessionwire.SubagentStateStopped:
		return controllerapi.SubagentStopped
	case sessionwire.SubagentStateKilled:
		return controllerapi.SubagentKilled
	default:
		return ""
	}
}

// sessionInputInfo names the sender from the source and the sender attributes the host stamped.
func sessionInputInfo(row sessionstore.SessionInput) controllerapi.SessionInputInfo {
	info := controllerapi.SessionInputInfo{
		ID: row.ID, SessionID: row.SessionID, Text: row.Content, ReceivedAt: row.ReceivedAt, State: string(row.State),
		SenderName: row.SenderName,
	}
	for _, file := range row.Files {
		info.Files = append(info.Files, controllerapi.FileInfo{Path: file.Path, Size: file.Size})
	}

	switch {
	case row.SenderApp != "":
		info.Sender, info.SenderID = controllerapi.InputSenderApp, row.SenderApp
	case row.SenderSessionID > 0:
		info.Sender, info.SenderSessionID = controllerapi.InputSenderSession, row.SenderSessionID
	case row.Source == sessionwire.InputSourceSchedule:
		info.Sender = controllerapi.InputSenderSchedule
	case row.Source == sessionwire.InputSourceUser:
		info.Sender, info.SenderID = controllerapi.InputSenderHuman, deliveryAuthor(row.DeliveryKey)
	default:
		info.Sender = controllerapi.InputSenderSession
	}

	return info
}

// deliveryAuthor reads <author> from a user:<author>:<key> delivery key; legacy user:<key> rows have none.
func deliveryAuthor(key string) string {
	rest, ok := strings.CutPrefix(key, "user:")
	if !ok {
		return ""
	}

	author, _, ok := strings.Cut(rest, ":")
	if !ok {
		return ""
	}

	return author
}
