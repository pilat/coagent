package sessionstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

func checkCommitFence(ctx context.Context, tx *sql.Tx, c sessionwire.Commit) error {
	var status sessionwire.SessionStatus

	var killed sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT status,killed_at FROM sessions WHERE id = ?`, c.SessionID).
		Scan(&status, &killed); err != nil {
		return fmt.Errorf("load session commit fence: %w", err)
	}

	if killed.Valid || status == sessionwire.SessionStatusKilled || status == sessionwire.SessionStatusTerminating ||
		(status == sessionwire.SessionStatusStopping && c.Mode != sessionwire.CommitLifecycle) {
		return ErrSessionStopping
	}

	return nil
}

func commitAcceptTx(
	ctx context.Context,
	tx *sql.Tx,
	c sessionwire.Commit,
	accept sessionwire.Accept,
	linkedID int64,
	result *sessionwire.CommitResult,
) error {
	input, err := loadInboxInput(ctx, tx, accept.InputID)
	if err != nil {
		return err
	}

	if input.SessionID != c.SessionID {
		return ErrInputNotFound
	}

	if input.State != sessionwire.InputStatePending {
		return sessionwire.ErrInputResolved
	}

	if accept.State != sessionwire.InputStateAccepted {
		return resolveCommitInputTx(ctx, tx, c, accept, input)
	}

	id := linkedID
	if id == 0 {
		message, err := insertPromotedMessage(ctx, tx, input, accept.Content)
		if err != nil {
			return err
		}

		id = message.ID
		result.MessageIDs = append(result.MessageIDs, id)
	}

	if err := acceptPendingInput(ctx, tx, input.ID, id, c.At); err != nil {
		return err
	}

	if err := activatePromotedInputSession(ctx, tx, c.SessionID, input.ID, c.At); err != nil {
		return err
	}

	if accept.ModelBound {
		if err := acceptModelInputTx(ctx, tx, c.SessionID); err != nil {
			return err
		}
	}

	if accept.SkillName != "" {
		return commitAcceptReceiptTx(ctx, tx, c, input, sessionwire.SkillReceiptText(accept.SkillName), result)
	}

	return nil
}

func applyStatePatchTx(
	ctx context.Context,
	tx *sql.Tx,
	sessionID int64,
	state sessionwire.StatePatch,
	ids []int64,
	at time.Time,
) error {
	if state.Candidate != nil {
		if err := applyCandidatePatchTx(ctx, tx, sessionID, state.Candidate, ids, at); err != nil {
			return err
		}
	}
	var sets []string
	var args []any

	if state.Iteration != nil {
		sets = append(sets, "iteration = ?")
		args = append(args, *state.Iteration)
	}

	if state.Status != nil {
		if !state.Status.Valid() {
			return errors.New("invalid session status")
		}

		sets = append(sets, "status = ?")
		args = append(args, *state.Status)
	}

	if state.TodoItems != nil {
		sets = append(sets, "todo_items = ?")
		args = append(args, string(*state.TodoItems))
	}

	sets, args = appendContextStateFields(sets, args, state)
	if state.MarkCompletionNudge {
		sets = append(sets, "completion_nudge_generation = model_input_generation")
	}

	if state.ConfirmedAnswerID != nil {
		sets = append(sets, "completion_check_confirmed_answer_id = ?")
		args = append(args, nullMessageID(*state.ConfirmedAnswerID))
	}

	if state.EmptyStopStreak != nil {
		sets = append(sets, "empty_stop_streak = ?")
		args = append(args, *state.EmptyStopStreak)
	}

	if len(sets) == 0 {
		return nil
	}

	if state.Iteration != nil || state.Status != nil {
		sets = append(sets, "updated_at = ?")
		args = append(args, at)
	}

	args = append(args, sessionID)
	//nolint:gosec // StatePatch selects fixed column names; every value is bound.
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE sessions SET `+strings.Join(sets, ",")+` WHERE id = ?`,
		args...); err != nil {
		return fmt.Errorf("apply session state: %w", err)
	}

	return nil
}

func resetContextTx(ctx context.Context, tx *sql.Tx, sessionID int64, at time.Time) error {
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE messages SET compacted_at = ? WHERE session_id = ? AND compacted_at IS NULL`,
		at,
		sessionID,
	); err != nil {
		return fmt.Errorf("reset transcript: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE sessions SET todo_items = '[]',context_baseline_model = '',context_baseline_prompt_tokens = 0,
  context_baseline_message_count = 0,completion_check_candidate_id = NULL,completion_check_confirmed_answer_id = NULL,empty_stop_streak = 0 WHERE id = ?`,
		sessionID,
	); err != nil {
		return fmt.Errorf("reset context state: %w", err)
	}

	return nil
}

func resolveCommitInputTx(
	ctx context.Context,
	tx *sql.Tx,
	c sessionwire.Commit,
	accept sessionwire.Accept,
	input *sessionwire.InboxInput,
) error {
	if accept.State != sessionwire.InputStateHandled && accept.State != sessionwire.InputStateRejected &&
		accept.State != sessionwire.InputStateCancelled ||
		accept.Reason == "" {
		return errors.New("invalid input resolution")
	}

	_, err := tx.ExecContext(
		ctx,
		`UPDATE session_inbox SET state = ?,resolved_at = ?,resolution_reason = ? WHERE id = ? AND state = 'pending'`,
		accept.State,
		c.At,
		accept.Reason,
		input.ID,
	)
	if err == nil && accept.InvalidateCompletion {
		return invalidateCompletionCheckTx(ctx, tx, c.SessionID)
	}

	if err != nil {
		return fmt.Errorf("commit accept tx: %w", err)
	}

	return nil
}

func acceptModelInputTx(ctx context.Context, tx *sql.Tx, sessionID int64) error {
	if err := advanceModelInputGeneration(ctx, tx, sessionID); err != nil {
		return err
	}

	return invalidateCompletionCheckTx(ctx, tx, sessionID)
}

func applyCandidatePatchTx(
	ctx context.Context,
	tx *sql.Tx,
	sessionID int64,
	change *sessionwire.CandidateChange,
	ids []int64,
	at time.Time,
) error {
	next := change.Next
	if change.NextRef >= 0 {
		if change.NextRef >= len(ids) {
			return errors.New("candidate message reference out of range")
		}

		next = ids[change.NextRef]
	}

	return setCompletionCandidate(ctx, tx, sessionID, change.Expected, next, at)
}

func appendContextStateFields(sets []string, args []any, state sessionwire.StatePatch) ([]string, []any) {
	if state.ClearContextBaseline {
		sets = append(
			sets,
			"context_baseline_model = ''",
			"context_baseline_prompt_tokens = 0",
			"context_baseline_message_count = 0",
		)
	}

	if state.ContextBaseline != nil {
		sets = append(
			sets,
			"context_baseline_model = ?",
			"context_baseline_prompt_tokens = ?",
			"context_baseline_message_count = ?",
		)
		args = append(
			args,
			state.ContextBaseline.Model,
			state.ContextBaseline.PromptTokens,
			state.ContextBaseline.MessageCount,
		)
	}

	if state.ContextOverhead != nil {
		encoded, err := json.Marshal(state.ContextOverhead)
		if err == nil {
			sets = append(
				sets,
				"attributes = json_set(COALESCE(attributes,'{}'), '$."+sessionwire.ContextOverheadAttribute+"', json(?))",
			)
			args = append(args, string(encoded))
		}
	}

	return sets, args
}

func commitAcceptReceiptTx(
	ctx context.Context,
	tx *sql.Tx,
	c sessionwire.Commit,
	input *sessionwire.InboxInput,
	receipt string,
	result *sessionwire.CommitResult,
) error {
	output, err := insertOutputTx(ctx, tx, OutputDraft{
		SessionID:     c.SessionID,
		Type:          sessionwire.OutputMessage,
		Content:       receipt,
		SourceKey:     fmt.Sprintf("input:%d:skill_receipt", input.ID),
		ReleasesInput: true,
		CreatedAt:     c.At,
	}, c.Mode)
	if err != nil {
		return err
	}

	if output != nil {
		result.Outputs = append(result.Outputs, output)
	}

	return nil
}
