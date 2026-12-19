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

const (
	inboxColumns                 = `id, session_id, source, raw_content, attributes, received_at, state, resolved_at, resolution_reason, accepted_message_id, COALESCE(delivery_key, '')`
	emptyInputCancellationReason = "empty input cancellation reason"
)

var (
	ErrNoPendingInput           = errors.New("session has no pending input")
	ErrInputNotFound            = errors.New("session input not found")
	ErrSessionNotAcceptingInput = errors.New("session is not accepting input")
)

// HasPendingAsyncInputByRoot reports process or subagent input addressed to the root tree.
//
//nolint:wsl_v5 // The EXISTS query is one bounded projection.
func (s *Store) HasPendingAsyncInputByRoot(ctx context.Context, rootID int64) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM session_inbox input
		JOIN sessions owner ON owner.id = input.session_id
		WHERE (owner.id = ? OR owner.root_id = ?)
			AND input.state = 'pending' AND input.source IN ('process', 'subagent')
	)`, rootID, rootID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("query pending async input by root: %w", err)
	}

	return exists, nil
}

func (s *Store) PeekPending(ctx context.Context, sessionID int64) (*sessionwire.InboxInput, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+inboxColumns+` FROM session_inbox
		 WHERE session_id = ? AND state = 'pending' ORDER BY id LIMIT 1`,
		sessionID,
	)

	input, err := scanInboxInput(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoPendingInput
	}

	if err != nil {
		return nil, fmt.Errorf("peek pending input for session %d: %w", sessionID, err)
	}

	return input, nil
}

func (s *Store) ListSessionsWithRecoverableInput(ctx context.Context) ([]int64, error) {
	args, err := readOnlyCommandArgs()
	if err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx, recoverableInputQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("list sessions with recoverable input: %w", err)
	}
	defer rows.Close()

	return scanSessionIDs(rows, "recoverable")
}

func (s *Store) HasAcceptedInput(ctx context.Context, sessionID int64) (bool, error) {
	var accepted bool
	if err := s.db.QueryRowContext(ctx, acceptedInputExistsQuery, sessionID).Scan(&accepted); err != nil {
		return false, fmt.Errorf("check accepted input for session %d: %w", sessionID, err)
	}

	return accepted, nil
}

// CancelPendingInput leaves an input unchanged once a round has taken it.
func (s *Store) CancelPendingInput(ctx context.Context, inputID int64, reason string) error {
	if reason == "" {
		return errors.New(emptyInputCancellationReason)
	}

	_, err := s.db.ExecContext(ctx, `UPDATE session_inbox
		SET state = 'cancelled', resolved_at = ?, resolution_reason = ?
		WHERE id = ? AND state = 'pending'`,
		time.Now().UTC(), reason, inputID,
	)
	if err != nil {
		return fmt.Errorf("cancel pending input %d: %w", inputID, err)
	}

	return nil
}

func (s *Store) CancelPendingInputs(
	ctx context.Context,
	sessionIDs []int64,
	reason string,
) (int64, error) {
	if len(sessionIDs) == 0 {
		return 0, nil
	}

	if reason == "" {
		return 0, errors.New(emptyInputCancellationReason)
	}

	sessionIDsJSON, err := json.Marshal(sessionIDs)
	if err != nil {
		return 0, fmt.Errorf("marshal session ids: %w", err)
	}

	result, err := s.db.ExecContext(ctx, `
		UPDATE session_inbox
		SET state = 'cancelled', resolved_at = ?, resolution_reason = ?
		WHERE state = 'pending'
			AND session_id IN (SELECT value FROM json_each(?))`,
		time.Now().UTC(), reason, sessionIDsJSON,
	)
	if err != nil {
		return 0, fmt.Errorf("cancel pending inputs: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("cancel inputs rows affected: %w", err)
	}

	return affected, nil
}

// CancelPendingInputsForStop preserves independently committed completion
// facts. A later explicit user resume observes them in the original FIFO.
func (s *Store) CancelPendingInputsForStop(
	ctx context.Context,
	sessionIDs []int64,
	reason string,
) (int64, error) {
	if len(sessionIDs) == 0 {
		return 0, nil
	}

	if reason == "" {
		return 0, errors.New(emptyInputCancellationReason)
	}

	sessionIDsJSON, err := json.Marshal(sessionIDs)
	if err != nil {
		return 0, fmt.Errorf("marshal session ids: %w", err)
	}

	result, err := s.db.ExecContext(ctx, `UPDATE session_inbox
		SET state = 'cancelled', resolved_at = ?, resolution_reason = ?
		WHERE state = 'pending'
			AND source NOT IN ('schedule', 'process', 'subagent')
			AND session_id IN (SELECT value FROM json_each(?))`,
		time.Now().UTC(), reason, sessionIDsJSON,
	)
	if err != nil {
		return 0, fmt.Errorf("cancel stopped session inputs: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("cancel stopped inputs rows affected: %w", err)
	}

	return affected, nil
}
