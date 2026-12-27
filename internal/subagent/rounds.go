package subagent

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Round start kinds and end states as subagent_rounds stores them.
const (
	roundStartSpawn    = "spawn"
	roundStartFollowUp = "follow_up"
	roundStartWake     = "wake"
	roundEndStopped    = "stopped"
	roundEndKilled     = "killed"
)

// roundStart is the cause and hand-over of a round being opened.
type roundStart struct {
	seq         int64
	blocking    bool
	kind        string
	inputID     int64
	fromMessage int64
}

var errRoundMissing = errors.New("subagent round row missing")

// openRoundTx records a round in the transaction that raised activation_seq to it.
func openRoundTx(ctx context.Context, tx *sql.Tx, childID int64, start roundStart, now time.Time) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO subagent_rounds
		(child_id, seq, blocking, start_kind, started_at, start_input_id, from_message_id)
		VALUES (?, ?, ?, ?, ?, NULLIF(?, 0), NULLIF(?, 0))`,
		childID, start.seq, start.blocking, start.kind, now.UnixMilli(), start.inputID, start.fromMessage)
	if err != nil {
		return fmt.Errorf("record subagent round %d: %w", start.seq, err)
	}

	return nil
}

// openSpawnRoundTx records round 1 with the child's initial input and the parent's task call.
func openSpawnRoundTx(
	ctx context.Context, tx *sql.Tx, childID int64, create Create, queued *sessionstore.Enqueued, now time.Time,
) error {
	start := roundStart{seq: 1, blocking: create.Blocking, kind: roundStartSpawn}
	if queued.Applied {
		start.inputID = queued.Input.ID
	}

	var err error
	if start.fromMessage, err = callMessageTx(ctx, tx, create.ParentID, create.TaskCallID); err != nil {
		return err
	}

	return openRoundTx(ctx, tx, childID, start, now)
}

// openNextRoundTx records the round Rearm or Resume just opened, from the earliest input it admits.
func openNextRoundTx(ctx context.Context, tx *sql.Tx, childID int64, followUpOnly bool, now time.Time) error {
	start := roundStart{kind: roundStartWake}

	if err := tx.QueryRowContext(ctx, `SELECT activation_seq FROM subagent_links WHERE child_id = ?`, childID).
		Scan(&start.seq); err != nil {
		return fmt.Errorf("load reopened round: %w", err)
	}

	var source, callID string
	var caller int64

	err := tx.QueryRowContext(ctx, `SELECT id, source,
		COALESCE(json_extract(attributes, '$.`+sessionwire.InputAttributeFollowUpSessionID+`'), 0),
		COALESCE(json_extract(attributes, '$.`+sessionwire.InputAttributeFollowUpCallID+`'), '')
		FROM session_inbox WHERE session_id = ? AND state = 'pending'
			AND (NOT ? OR source IN ('user', 'agent'))
		ORDER BY id LIMIT 1`, childID, followUpOnly).Scan(&start.inputID, &source, &caller, &callID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("load round opening input: %w", err)
	}

	if src := sessionwire.InputSource(source); src == sessionwire.InputSourceUser ||
		src == sessionwire.InputSourceAgent {
		start.kind = roundStartFollowUp
	}

	if start.fromMessage, err = callMessageTx(ctx, tx, caller, callID); err != nil {
		return err
	}

	return openRoundTx(ctx, tx, childID, start, now)
}

// endRoundTx ends the link's current round; strict fails the transition when no open round matched.
func endRoundTx(
	ctx context.Context,
	tx *sql.Tx,
	childID int64,
	state, outcome string,
	now time.Time,
	strict bool,
) error {
	result, err := tx.ExecContext(ctx, `UPDATE subagent_rounds SET end_state = ?, outcome = ?, ended_at = ?
		WHERE child_id = ? AND end_state IS NULL
			AND seq = (SELECT activation_seq FROM subagent_links WHERE child_id = ?)`,
		state, outcome, now.UnixMilli(), childID, childID)
	if err != nil {
		return fmt.Errorf("end subagent round: %w", err)
	}

	return requireRoundRow(result, strict, childID)
}

// deliverRoundTx records that round seq's result reached the parent; inputID 0 means it was suppressed.
func deliverRoundTx(ctx context.Context, tx *sql.Tx, childID, seq, inputID int64, now time.Time) error {
	result, err := tx.ExecContext(ctx, `UPDATE subagent_rounds SET delivered_at = ?, delivered_input_id = NULLIF(?, 0)
		WHERE child_id = ? AND seq = ? AND end_state IS NOT NULL AND delivered_at IS NULL`,
		now.UnixMilli(), inputID, childID, seq)
	if err != nil {
		return fmt.Errorf("deliver subagent round: %w", err)
	}

	return requireRoundRow(result, true, childID)
}

// callMessageTx finds the caller's assistant message carrying callID; 0 when none matches.
func callMessageTx(ctx context.Context, tx *sql.Tx, sessionID int64, callID string) (int64, error) {
	if sessionID == 0 || callID == "" {
		return 0, nil
	}

	var id int64

	err := tx.QueryRowContext(ctx, `SELECT id FROM messages
		WHERE session_id = ? AND role = 'assistant' AND tool_calls IS NOT NULL AND instr(tool_calls, ?) > 0
		ORDER BY id DESC LIMIT 1`, sessionID, `"ID":"`+callID+`"`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}

	if err != nil {
		return 0, fmt.Errorf("find round call message: %w", err)
	}

	return id, nil
}

func requireRoundRow(result sql.Result, strict bool, childID int64) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("subagent round rows affected: %w", err)
	}

	if strict && rows != 1 {
		return fmt.Errorf("child %d: %w", childID, errRoundMissing)
	}

	return nil
}
