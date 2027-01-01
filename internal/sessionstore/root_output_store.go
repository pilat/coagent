package sessionstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

func (s *Store) CreateRoot(
	ctx context.Context,
	create RootCreate,
) (*sessionwire.SessionRecord, *sessionwire.OutputCommit, error) {
	var record *sessionwire.SessionRecord
	var output *sessionwire.OutputCommit
	err := s.WithTx(ctx, func(tx *sql.Tx) error {
		var err error
		record, output, err = CreateRootTx(ctx, tx, create)

		return err
	})

	return record, output, err
}

// CreateRootTx creates a root with its opened row and first input inside a WithTx transaction of the caller.
func CreateRootTx(
	ctx context.Context,
	tx *sql.Tx,
	create RootCreate,
) (*sessionwire.SessionRecord, *sessionwire.OutputCommit, error) {
	if create.ProjectID <= 0 || create.Name == "" || create.WorkDir == "" {
		return nil, nil, errors.New("manager root requires project, name, and work dir")
	}

	if create.ReasoningLevel == "" {
		create.ReasoningLevel = defaultReasoningLevel
	}

	now := time.Now().UTC()

	record, err := insertRoot(ctx, tx, create, now)
	if err != nil {
		return nil, nil, err
	}

	output, err := insertLifecycleOutput(
		ctx,
		tx,
		record.ID,
		sessionwire.OutputSessionOpened,
		map[string]any{
			outputAttributeName:    create.Name,
			outputAttributeWorkDir: create.WorkDir,
		},
		fmt.Sprintf("session:%d:opened", record.ID),
		now,
	)
	if err != nil {
		return record, nil, err
	}

	if create.Input.Content != "" {
		create.Input.SessionID = record.ID
		if _, err := EnqueueTx(ctx, tx, create.Input); err != nil {
			return record, output, err
		}
	}

	if create.Watcher != 0 {
		_, err = ArmWatchTx(ctx, tx, create.Watcher, record.ID, false)
	}

	return record, output, err
}

func (s *Store) ReplaceRoot(
	ctx context.Context,
	oldSessionID int64,
	name, workDir string,
) (*sessionwire.SessionRecord, *sessionwire.OutputCommit, error) {
	return s.replaceRoot(ctx, oldSessionID, 0, name, workDir)
}

func (s *Store) ReplaceRootForInput(
	ctx context.Context,
	oldSessionID, inputID int64,
	name, workDir string,
) (*sessionwire.SessionRecord, *sessionwire.OutputCommit, error) {
	if inputID <= 0 {
		return nil, nil, errors.New("manager root replacement requires command input")
	}

	return s.replaceRoot(ctx, oldSessionID, inputID, name, workDir)
}

func (s *Store) replaceRoot(
	ctx context.Context,
	oldSessionID, inputID int64,
	name, workDir string,
) (*sessionwire.SessionRecord, *sessionwire.OutputCommit, error) {
	if oldSessionID <= 0 || name == "" || workDir == "" {
		return nil, nil, errors.New("manager root replacement requires session, name, and work dir")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("begin manager root replacement: %w", err)
	}

	defer func() { _ = tx.Rollback() }()

	old, err := loadReplacementRoot(ctx, tx, oldSessionID)
	if err != nil {
		return nil, nil, err
	}

	now := time.Now().UTC()

	result, err := tx.ExecContext(ctx, `
		UPDATE sessions SET status = 'terminating', updated_at = ?
		WHERE id = ? AND killed_at IS NULL AND status NOT IN ('terminating', 'killed')`, now, oldSessionID)
	if err != nil {
		return nil, nil, fmt.Errorf("mark replacement root terminating: %w", err)
	}

	if err := requireOneSessionUpdate(result, oldSessionID); err != nil {
		return nil, nil, err
	}

	if err := handleReplacementInput(ctx, tx, inputID, oldSessionID, now); err != nil {
		return nil, nil, err
	}

	delete(old.Attributes, TitleAttribute)

	newRecord, err := insertRoot(ctx, tx, RootCreate{
		ProjectID: old.ProjectID, Model: old.Model, ReasoningLevel: old.ReasoningLevel, Attributes: old.Attributes,
	}, now)
	if err != nil {
		return nil, nil, err
	}

	attrs := map[string]any{
		"old_session_id":       oldSessionID,
		"new_session_id":       newRecord.ID,
		outputAttributeName:    name,
		outputAttributeWorkDir: workDir,
	}

	commit, err := insertLifecycleOutput(ctx, tx, newRecord.ID, sessionwire.OutputSessionReplaced, attrs,
		fmt.Sprintf("session:%d:replaced:%d", oldSessionID, newRecord.ID), now)
	if err != nil {
		return nil, nil, err
	}

	if err := replaceChatTx(ctx, tx, oldSessionID, newRecord.ID, inputID, now); err != nil {
		return nil, nil, err
	}

	if _, err := tx.ExecContext(ctx, `UPDATE session_watches SET target_id = ? WHERE target_id = ?`,
		newRecord.ID, oldSessionID); err != nil {
		return nil, nil, fmt.Errorf("move replacement watches: %w", err)
	}

	if err := replaceProjectChatTx(ctx, tx, oldSessionID, newRecord.ID); err != nil {
		return nil, nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit manager root replacement: %w", err)
	}

	return newRecord, commit, nil
}

func loadReplacementRoot(ctx context.Context, tx *sql.Tx, sessionID int64) (*sessionwire.SessionRecord, error) {
	record, err := scanSession(
		tx.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE id = ?`, sessionID),
	)
	if err != nil {
		return nil, fmt.Errorf("load replacement root: %w", err)
	}

	if record.ParentID != 0 || record.KilledAt != nil || record.Status == sessionwire.SessionStatusTerminating ||
		record.Status == sessionwire.SessionStatusKilled {
		return nil, errors.New("session cannot be replaced")
	}

	return record, nil
}

func handleReplacementInput(ctx context.Context, tx *sql.Tx, inputID, sessionID int64, now time.Time) error {
	if inputID == 0 {
		return nil
	}

	result, err := tx.ExecContext(ctx, `
		UPDATE session_inbox SET state = 'handled', resolved_at = ?, resolution_reason = 'clear'
		WHERE id = ? AND session_id = ? AND state = 'pending'`, now, inputID, sessionID)
	if err != nil {
		return fmt.Errorf("handle clear input: %w", err)
	}

	return requireOnePendingResolution(ctx, tx, result, inputID)
}

func replaceChatTx(ctx context.Context, tx *sql.Tx, oldID, newID, inputID int64, now time.Time) error {
	if inputID > 0 {
		if _, err := insertOutputTx(ctx, tx, OutputDraft{
			SessionID: newID, Type: sessionwire.OutputMessage, Content: "Session cleared.",
			SourceKey: fmt.Sprintf("input:%d:clear:result", inputID), ReleasesInput: true, CreatedAt: now,
		}, sessionwire.CommitLifecycle); err != nil {
			return err
		}
	}

	if _, err := tx.ExecContext(ctx, `UPDATE chat_focus SET session_id = ?, last_sent_id = NULL WHERE session_id = ?`,
		newID, oldID); err != nil {
		return fmt.Errorf("transfer replacement chat focus: %w", err)
	}

	return nil
}

func insertRoot(
	ctx context.Context,
	tx *sql.Tx,
	create RootCreate,
	now time.Time,
) (*sessionwire.SessionRecord, error) {
	if create.Attributes == nil {
		create.Attributes = map[string]any{}
	}

	attrs, err := json.Marshal(create.Attributes)
	if err != nil {
		return nil, fmt.Errorf("marshal manager root attributes: %w", err)
	}

	result, err := tx.ExecContext(ctx, `
		INSERT INTO sessions (project_id, model, reasoning_level, attributes, agent_type, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		create.ProjectID, create.Model, create.ReasoningLevel, string(attrs), rootAgentType, now, now)
	if err != nil {
		return nil, fmt.Errorf("insert manager root: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("manager root id: %w", err)
	}

	return &sessionwire.SessionRecord{
		ID:             id,
		ProjectID:      create.ProjectID,
		Model:          create.Model,
		ReasoningLevel: create.ReasoningLevel,
		AgentType:      rootAgentType,
		Status:         sessionwire.SessionStatusActive,
		Attributes:     cloneAttributes(create.Attributes),
		CreatedAt:      now,
		UpdatedAt:      now,
	}, nil
}

func insertLifecycleOutput(
	ctx context.Context,
	tx *sql.Tx,
	sessionID int64,
	kind sessionwire.OutputType,
	attrs map[string]any,
	key string,
	now time.Time,
) (*sessionwire.OutputCommit, error) {
	return insertOutputTx(ctx, tx, OutputDraft{
		SessionID: sessionID, Type: kind, Attributes: attrs,
		SourceKey: key, CreatedAt: now,
	}, sessionwire.CommitLifecycle)
}
