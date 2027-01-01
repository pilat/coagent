package sessionstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const liveProjectChatSQL = ` FROM projects p JOIN sessions s ON s.id = p.chat_session_id
	WHERE p.id = ? AND ` + liveChatRootSQL

// OpenProjectChat returns the live root that is the chat of the project, or creates it in the same transaction.
func (s *Store) OpenProjectChat(ctx context.Context, create RootCreate) (int64, error) {
	var id int64

	err := s.WithTx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT s.id`+liveProjectChatSQL, create.ProjectID).Scan(&id)
		if err == nil {
			return nil
		}

		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("look for the live chat: %w", err)
		}

		record, _, err := CreateRootTx(ctx, tx, create)
		if err != nil {
			return err
		}

		id = record.ID

		if _, err := tx.ExecContext(ctx, `UPDATE projects SET chat_session_id = ? WHERE id = ?`,
			id, create.ProjectID); err != nil {
			return fmt.Errorf("name the chat: %w", err)
		}

		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("open the chat of project %d: %w", create.ProjectID, err)
	}

	return id, nil
}

// TellProjectChatTx queues an outcome for the current chat in the producer's transaction.
func TellProjectChatTx(ctx context.Context, tx *sql.Tx, projectID int64, input Input) error {
	err := tx.QueryRowContext(ctx, `SELECT s.id`+liveProjectChatSQL, projectID).Scan(&input.SessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("look for the live chat: %w", err)
	}

	queued, err := EnqueueTx(ctx, tx, input)
	if err != nil {
		return err
	}

	if !queued.Applied {
		return nil
	}

	if _, err := tx.ExecContext(ctx, `UPDATE sessions SET episode_started_at = ?
		WHERE id = ? AND episode_started_at IS NULL`, time.Now().UTC(), input.SessionID); err != nil {
		return fmt.Errorf("start the chat's first episode: %w", err)
	}

	return nil
}

// ChatProject returns the project whose live chat the session is; false for every other session.
func (s *Store) ChatProject(ctx context.Context, sessionID int64) (ProjectRow, bool, error) {
	project := ProjectRow{ChatSessionID: sessionID}

	err := s.db.QueryRowContext(ctx, `SELECT p.id, p.name, p.work_dir, p.hidden
		FROM projects p JOIN sessions s ON s.id = p.chat_session_id WHERE s.id = ? AND `+liveChatRootSQL, sessionID).
		Scan(&project.ID, &project.Name, &project.WorkDir, &project.Hidden)
	if errors.Is(err, sql.ErrNoRows) {
		return ProjectRow{}, false, nil
	}

	if err != nil {
		return ProjectRow{}, false, fmt.Errorf("look for the project of chat %d: %w", sessionID, err)
	}

	return project, true, nil
}

// replaceProjectChatTx keeps the project's chat when its root is cleared.
func replaceProjectChatTx(ctx context.Context, tx *sql.Tx, oldID, newID int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET chat_session_id = ? WHERE chat_session_id = ?`,
		newID, oldID); err != nil {
		return fmt.Errorf("move the project's chat: %w", err)
	}

	return nil
}
