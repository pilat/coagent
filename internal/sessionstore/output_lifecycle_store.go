package sessionstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

// lifecycleKill mirrors the daemon's canonical /kill command name.
const lifecycleKill = "kill"

// lifecycleStop mirrors the daemon's canonical /stop command name.
const lifecycleStop = "stop"

// BeginLifecycleInput records the durable fence before the runner is cancelled.
// The command comes from the daemon's central classification, not from re-parsing
// stored content here.
func (s *Store) BeginLifecycleInput(
	ctx context.Context,
	inputID int64,
	command, content string,
) (*sessionwire.OutputCommit, error) {
	if content == "" {
		return nil, errors.New("empty lifecycle output")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin lifecycle input: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	input, err := loadInboxInput(ctx, tx, inputID)
	if err != nil {
		return nil, err
	}

	if input.State != sessionwire.InputStatePending {
		return nil, fmt.Errorf("%w: input %d is %s", sessionwire.ErrInputResolved, inputID, input.State)
	}

	if err := requireOutputRoot(ctx, tx, input.SessionID); err != nil {
		return nil, err
	}

	now := time.Now().UTC()

	// Stop parks a tree it intends to finish itself; kill hands the root to boot
	// reconciliation, which selects kill cleanup by the absence of a replacement.
	fence := sessionwire.SessionStatusStopping
	if command == lifecycleKill {
		fence = sessionwire.SessionStatusTerminating
	}

	result, err := tx.ExecContext(ctx, `
		UPDATE sessions SET status = ?, updated_at = ?
		WHERE id = ? AND killed_at IS NULL
			AND status IN ('active', 'completed', 'suspended', 'error', 'stopped')`, fence, now, input.SessionID)
	if err != nil {
		return nil, fmt.Errorf("start lifecycle fence: %w", err)
	}

	if err := requireOneSessionUpdate(result, input.SessionID); err != nil {
		return nil, err
	}

	result, err = tx.ExecContext(ctx, `
		UPDATE session_inbox SET state = 'handled', resolved_at = ?, resolution_reason = ?
		WHERE id = ? AND state = 'pending'`, now, command, inputID)
	if err != nil {
		return nil, fmt.Errorf("handle lifecycle input: %w", err)
	}

	if err := requireOnePendingResolution(ctx, tx, result, inputID); err != nil {
		return nil, err
	}

	outputID, err := insertLifecycleAcknowledgement(ctx, tx, input.SessionID, inputID, command, content, now)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit lifecycle input: %w", err)
	}

	return &sessionwire.OutputCommit{OutputID: outputID}, nil
}

// MarkSessionKilledWithOutput omits a close row for a terminating old root;
// clear transfers that manager surface to its replacement.
func (s *Store) MarkSessionKilledWithOutput(
	ctx context.Context,
	sessionID int64,
	cancelledProcesses int,
) (*sessionwire.OutputCommit, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin killed output: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	record, err := scanSession(
		tx.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE id = ?`, sessionID),
	)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	includeDescendants := record.ParentID == 0

	if record.KilledAt != nil {
		if err := cancelPendingInputTree(ctx, tx, sessionID, includeDescendants, now); err != nil {
			return nil, err
		}

		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("commit killed input cleanup: %w", err)
		}

		//nolint:nilnil // an already-closed root has no further lifecycle output.
		return nil, nil
	}

	result, err := tx.ExecContext(ctx,
		`UPDATE sessions SET status = 'killed', killed_at = ?, updated_at = ? WHERE id = ? AND killed_at IS NULL`,
		now, now, sessionID)
	if err != nil {
		return nil, fmt.Errorf("mark session killed: %w", err)
	}

	if err := requireOneSessionUpdate(result, sessionID); err != nil {
		return nil, err
	}

	if err := cancelPendingInputTree(ctx, tx, sessionID, includeDescendants, now); err != nil {
		return nil, err
	}

	replaced := false
	if record.ParentID == 0 {
		replaced, err = hasReplacementRow(ctx, tx, sessionID)
		if err != nil {
			return nil, err
		}
	}

	if record.ParentID != 0 || replaced {
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("commit killed session: %w", err)
		}
		//nolint:nilnil // Subagents and replacement roots have no close output.
		return nil, nil
	}

	outputID, err := insertClosedOutput(ctx, tx, sessionID, now, cancelledProcesses)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit killed output: %w", err)
	}

	return &sessionwire.OutputCommit{OutputID: outputID}, nil
}

// /stop keeps input blocked until its separate completion row commits.
func insertLifecycleAcknowledgement(
	ctx context.Context,
	tx *sql.Tx,
	sessionID, inputID int64,
	command, content string,
	now time.Time,
) (int64, error) {
	kind := sessionwire.OutputMessage
	releases := true

	key := fmt.Sprintf("input:%d:%s:result", inputID, command)
	if command == lifecycleStop {
		releases = false
		key = fmt.Sprintf("input:%d:stop:started", inputID)
	}

	out, err := insertOutputTx(ctx, tx, OutputDraft{
		SessionID: sessionID, Type: kind, Content: content, SourceKey: key,
		CreatedAt: now, ReleasesInput: releases,
	}, sessionwire.CommitLifecycle)
	if err != nil {
		return 0, err
	}

	if out == nil {
		return 0, nil
	}

	return out.OutputID, nil
}

func hasReplacementRow(
	ctx context.Context,
	q interface {
		QueryRowContext(context.Context, string, ...any) *sql.Row
	},
	sessionID int64,
) (bool, error) {
	var replaced int64

	err := q.QueryRowContext(ctx, `
		SELECT 1 FROM session_outbox
		WHERE type = 'session_replaced'
			AND json_extract(attributes, '$.old_session_id') = ?
		LIMIT 1`, sessionID).Scan(&replaced)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("load replacement row: %w", err)
	}

	return true, nil
}

func insertClosedOutput(
	ctx context.Context,
	tx *sql.Tx,
	sessionID int64,

	now time.Time,
	cancelledProcesses int,
) (int64, error) {
	out, err := insertOutputTx(ctx, tx, OutputDraft{
		SessionID: sessionID, Type: sessionwire.OutputSessionClosed,
		Content:    fmt.Sprintf("Session killed. Cancelled background processes: %d", cancelledProcesses),
		Attributes: map[string]any{"reason": killedReason, "cancelled_processes": cancelledProcesses},
		SourceKey:  fmt.Sprintf("session:%d:closed", sessionID), CreatedAt: now, ReleasesInput: true,
	}, sessionwire.CommitLifecycle)
	if err != nil {
		return 0, err
	}

	if out == nil {
		return 0, nil
	}

	return out.OutputID, nil
}
