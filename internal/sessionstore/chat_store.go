package sessionstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

const liveChatRootSQL = `s.parent_id = 0 AND s.killed_at IS NULL
	AND s.status NOT IN ('terminating', 'killed')`

// signalAttributesSQL reads the inbox row named by an outcome's input:<id>:signal key.
const signalAttributesSQL = `CASE WHEN source_key LIKE 'input:%:signal' THEN (SELECT
	i.attributes FROM session_inbox i
	WHERE i.id = CAST(substr(source_key, 7, length(source_key) - 13) AS INTEGER)
		AND i.session_id = session_outbox.session_id) END`

const signalIDsSQL = `COALESCE(json_extract(` + signalAttributesSQL + `, '$.` +
	sessionwire.InputAttributeSignalTargetID + `'), 0) AS signal_target,
	COALESCE(json_extract(` + signalAttributesSQL + `, '$.` +
	sessionwire.InputAttributeSignalRunID + `'), 0) AS signal_run`

// untypedTimeLayouts mirrors the driver's own fallback layouts for a typed time column.
var untypedTimeLayouts = []string{
	"2006-01-02 15:04:05.999999999-07:00",
	"2006-01-02T15:04:05.999999999-07:00",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04",
	"2006-01-02T15:04",
	"2006-01-02",
}

// ChatOutput includes non-rendering lifecycle rows that still advance the chat cursor.
type ChatOutput struct {
	ID        int64
	SessionID int64
	Name      string
	Type      sessionwire.OutputType
	Content   string
	CreatedAt time.Time
	// File is the file the row announces; nil for other rows.
	File *sessionwire.File
	// Kind is a WatchKind derived from the row's source key: step, answer, notice and so on.
	Kind string
	// SignalTargetID is the watched root an outcome signal row reports on; 0 for other rows.
	SignalTargetID int64
	// SignalRunID names the run that ended for a project's chat.
	SignalRunID int64
	// InputID is the inbox row a sent-message copy mirrors; 0 for other rows.
	InputID int64
	StepCalls
	messageID int64
}

// ChatSession describes a live root as a session list shows it.
type ChatSession struct {
	ID             int64
	Name           string
	ProjectName    string
	Title          string
	WorkDir        string
	Model          string
	ReasoningLevel string
	Status         sessionwire.SessionStatus
	Attributes     map[string]any
	Orchestrator   bool
	Scheduled      bool
	ProjectChat    bool
	Activity       time.Time
	// Latest is the newest output row with its content clipped to one line; nil while there is none.
	Latest *ChatOutput
	// The durable inputs of a turn outcome; the caller adds runner state.
	PendingInput   bool
	BackgroundWake bool
	BudgetFired    bool
	// ErrorWake: pending schedule or agent input arrived after the root last changed, restarting an errored turn.
	ErrorWake bool
	// ContextTokens is the last provider-measured prompt size on the current model; 0 when none.
	ContextTokens int
	// LastAsk is the newest pending or model-accepted sent input, with only its source and sender; nil when none.
	LastAsk *SessionInput
}

// BindChat preserves the user's selection across manager restarts.
func (s *Store) BindChat(ctx context.Context, managerID, chatID string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO chat_focus (manager_id, chat_id, session_id, last_sent_id)
		VALUES (?, ?, NULL, NULL) ON CONFLICT(manager_id, chat_id) DO NOTHING`, managerID, chatID)
	if err != nil {
		return fmt.Errorf("bind chat: %w", err)
	}

	return nil
}

// ChatFocus returns zero when no session is selected.
func (s *Store) ChatFocus(ctx context.Context, managerID, chatID string) (int64, error) {
	var sessionID sql.NullInt64

	err := s.db.QueryRowContext(ctx, `SELECT session_id FROM chat_focus
		WHERE manager_id = ? AND chat_id = ?`, managerID, chatID).Scan(&sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}

	if err != nil {
		return 0, fmt.Errorf("load chat focus: %w", err)
	}

	return sessionID.Int64, nil
}

// SetChatFocus validates the root in the same statement that changes the chat binding.
func (s *Store) SetChatFocus(ctx context.Context, managerID, chatID string, sessionID int64) error {
	result, err := s.db.ExecContext(ctx, `INSERT INTO chat_focus (manager_id, chat_id, session_id, last_sent_id)
		SELECT ?, ?, s.id, NULL FROM sessions s WHERE s.id = ? AND `+liveChatRootSQL+`
		ON CONFLICT(manager_id, chat_id) DO UPDATE SET session_id = excluded.session_id, last_sent_id = NULL`,
		managerID, chatID, sessionID)
	if err != nil {
		return fmt.Errorf("set chat focus: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count chat focus update: %w", err)
	}

	if affected == 0 {
		return fmt.Errorf("#%d is not a live session", sessionID)
	}

	return nil
}

// ResetChatFocus leaves a newer selection untouched.
func (s *Store) ResetChatFocus(ctx context.Context, managerID, chatID string, from int64) (bool, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE chat_focus SET session_id = NULL, last_sent_id = NULL
		WHERE manager_id = ? AND chat_id = ? AND session_id = ?`, managerID, chatID, from)
	if err != nil {
		return false, fmt.Errorf("reset chat focus: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("count chat focus reset: %w", err)
	}

	return affected == 1, nil
}

// ChatOutputs includes lifecycle rows so delivery can consume their positions in the log.
func (s *Store) ChatOutputs(
	ctx context.Context,
	sessionID, after int64,
	limit int,
) ([]ChatOutput, error) {
	if limit <= 0 {
		return nil, errors.New("chat output limit must be positive")
	}

	name, err := s.chatOutputName(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, session_id, type, content, created_at, source_key, `+signalIDsSQL+`, `+outputFileSQL+` FROM session_outbox
		WHERE session_id = ? AND id > ? ORDER BY id LIMIT ?`,
		sessionID,
		after,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("load chat outputs: %w", err)
	}
	defer rows.Close()

	outputs, err := scanChatOutputs(rows, name)
	if err != nil {
		return nil, err
	}

	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close chat outputs: %w", err)
	}

	if err := s.chatStepCalls(ctx, sessionID, outputs); err != nil {
		return nil, err
	}

	return outputs, nil
}

// ChatOutputsBefore pages backwards through a root's log: the newest limit rows below before
// (the whole log when before is 0), oldest first, and whether older rows remain.
func (s *Store) ChatOutputsBefore(
	ctx context.Context,
	sessionID, before int64,
	limit int,
) ([]ChatOutput, bool, error) {
	if limit <= 0 {
		return nil, false, errors.New("chat output limit must be positive")
	}

	if before <= 0 {
		before = math.MaxInt64
	}

	name, err := s.chatOutputName(ctx, sessionID)
	if err != nil {
		return nil, false, err
	}

	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, session_id, type, content, created_at, source_key, `+signalIDsSQL+`, `+outputFileSQL+` FROM session_outbox
		WHERE session_id = ? AND id < ? ORDER BY id DESC LIMIT ?`,
		sessionID,
		before,
		limit+1,
	)
	if err != nil {
		return nil, false, fmt.Errorf("load older chat outputs: %w", err)
	}
	defer rows.Close()

	outputs, err := scanChatOutputs(rows, name)
	if err != nil {
		return nil, false, err
	}

	more := len(outputs) > limit
	if more {
		outputs = outputs[:limit]
	}

	slices.Reverse(outputs)

	if err := s.chatStepCalls(ctx, sessionID, outputs); err != nil {
		return nil, false, err
	}

	return outputs, more, nil
}

// ChatCursor reads the focus and its entry obligation in one snapshot.
func (s *Store) ChatCursor(ctx context.Context, managerID, chatID string) (int64, int64, bool, error) {
	var session, cursor sql.NullInt64

	err := s.db.QueryRowContext(ctx, `SELECT session_id,last_sent_id FROM chat_focus
		WHERE manager_id = ? AND chat_id = ?`, managerID, chatID).Scan(&session, &cursor)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, nil
	}

	if err != nil {
		return 0, 0, false, fmt.Errorf("load chat cursor: %w", err)
	}

	return session.Int64, cursor.Int64, cursor.Valid, nil
}

// ChatEntry snapshots the renderable tail and the position beyond all current rows together.
func (s *Store) ChatEntry(ctx context.Context, sessionID int64, limit int) ([]ChatOutput, int64, error) {
	if limit <= 0 {
		return nil, 0, errors.New("chat entry limit must be positive")
	}

	name, err := s.chatOutputName(ctx, sessionID)
	if err != nil {
		return nil, 0, err
	}

	rows, err := s.db.QueryContext(ctx, `WITH newest AS (
		SELECT COALESCE(MAX(id),0) AS id FROM session_outbox WHERE session_id = ?
	), tail AS (
		SELECT id,type,content,created_at,source_key,`+signalIDsSQL+`,`+outputFileSQL+` AS file FROM session_outbox
			WHERE session_id = ? AND type NOT IN ('session_opened','session_replaced') ORDER BY id DESC LIMIT ?
	)
	SELECT newest.id,tail.id,tail.type,tail.content,tail.created_at,tail.source_key,tail.signal_target,tail.signal_run,tail.file
	FROM newest LEFT JOIN tail ON TRUE ORDER BY tail.id`,
		sessionID, sessionID, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("load chat entry: %w", err)
	}
	defer rows.Close()

	var outputs []ChatOutput

	var newest int64

	for rows.Next() {
		var id, signal, run sql.NullInt64

		var kind, content, key, rawFile sql.NullString

		var created any
		if err := rows.Scan(&newest, &id, &kind, &content, &created, &key, &signal, &run, &rawFile); err != nil {
			return nil, 0, fmt.Errorf("scan chat entry: %w", err)
		}

		file, err := decodeOutputFile(rawFile)
		if err != nil {
			return nil, 0, err
		}

		if id.Valid {
			outputs = append(outputs, ChatOutput{
				ID:             id.Int64,
				SessionID:      sessionID,
				Name:           name,
				Type:           sessionwire.OutputType(kind.String),
				Content:        content.String,
				File:           file,
				CreatedAt:      untypedTime(created),
				Kind:           watchKind(sessionwire.OutputType(kind.String), key.String),
				SignalTargetID: signal.Int64,
				SignalRunID:    run.Int64,
				InputID:        sentInputID(key.String),
				messageID:      stepMessageID(key.String),
			})
		}
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate chat entry: %w", err)
	}

	if err := s.chatStepCalls(ctx, sessionID, outputs); err != nil {
		return nil, 0, err
	}

	return outputs, newest, nil
}

// EnterChat acknowledges an entry only while its focus still owes one.
func (s *Store) EnterChat(ctx context.Context, managerID, chatID string, sessionID, newest int64) (bool, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE chat_focus SET last_sent_id = ?
		WHERE manager_id = ? AND chat_id = ? AND session_id = ? AND last_sent_id IS NULL`,
		newest, managerID, chatID, sessionID)
	if err != nil {
		return false, fmt.Errorf("enter chat: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("count chat entry: %w", err)
	}

	return affected == 1, nil
}

// AdvanceChat cannot consume an entry requested by a re-switch to the same focus.
func (s *Store) AdvanceChat(ctx context.Context, managerID, chatID string, sessionID, id int64) (bool, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE chat_focus SET last_sent_id = ?
		WHERE manager_id = ? AND chat_id = ? AND session_id = ?
			AND last_sent_id IS NOT NULL AND last_sent_id < ?`, id, managerID, chatID, sessionID, id)
	if err != nil {
		return false, fmt.Errorf("advance chat: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("count chat advance: %w", err)
	}

	return affected == 1, nil
}

func (s *Store) chatOutputName(ctx context.Context, sessionID int64) (string, error) {
	return chatOutputName(ctx, s.db, sessionID)
}

func chatOutputName(ctx context.Context, q execer, sessionID int64) (string, error) {
	var project, title string

	err := q.QueryRowContext(ctx, `SELECT p.name,
		COALESCE(json_extract(s.attributes, '$.title'), '') FROM sessions s
		JOIN projects p ON p.id = s.project_id WHERE s.id = ?`, sessionID).
		Scan(&project, &title)
	if err != nil {
		return "", fmt.Errorf("load chat output name: %w", err)
	}

	return ChatDisplayName(project, title), nil
}

// scanChatOutputs reads the output, signal IDs and file
// columns of rows belonging to the root named name.
func scanChatOutputs(rows *sql.Rows, name string) ([]ChatOutput, error) {
	var outputs []ChatOutput

	for rows.Next() {
		var output ChatOutput

		var key, rawFile sql.NullString
		if err := rows.Scan(
			&output.ID,
			&output.SessionID,
			&output.Type,
			&output.Content,
			&output.CreatedAt,
			&key,
			&output.SignalTargetID,
			&output.SignalRunID,
			&rawFile,
		); err != nil {
			return nil, fmt.Errorf("scan chat output: %w", err)
		}

		file, err := decodeOutputFile(rawFile)
		if err != nil {
			return nil, err
		}

		output.File = file
		output.Name = name
		output.Kind = watchKind(output.Type, key.String)
		output.InputID = sentInputID(key.String)
		output.messageID = stepMessageID(key.String)
		outputs = append(outputs, output)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate chat outputs: %w", err)
	}

	return outputs, nil
}

// sentInputID reads the inbox id from a sent-message copy's input:<id>:sent key; 0 for any other key.
func sentInputID(key string) int64 {
	var id int64
	if _, err := fmt.Sscanf(key, "input:%d:sent", &id); err != nil || !strings.HasSuffix(key, ":sent") {
		return 0
	}

	return id
}

// untypedTime decodes a time column that lost its declared type (subquery, expression, CTE) and scans as
// text, accepting the forms the driver itself parses, including its default time.Time.String() encoding.
func untypedTime(value any) time.Time {
	switch v := value.(type) {
	case time.Time:
		return v
	case string:
		if i := strings.Index(v, " m="); i >= 0 {
			v = v[:i]
		}

		if parsed, err := time.Parse("2006-01-02 15:04:05.999999999 -0700 MST", v); err == nil {
			return parsed
		}

		v = strings.TrimSuffix(v, "Z")
		for _, layout := range untypedTimeLayouts {
			if parsed, err := time.Parse(layout, v); err == nil {
				return parsed
			}
		}
	}

	return time.Time{}
}
