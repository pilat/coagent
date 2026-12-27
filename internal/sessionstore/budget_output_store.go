//nolint:wrapcheck // Store scanners attach operation context at their callers.; nosemgrep: semgrep.coagent-no-preamble-before-package
package sessionstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/sessionwire"
)

const budgetSelect = `SELECT root_session_id, state, generation, armed_at, baseline_cost_usd,
	cost_limit_usd, duration_seconds, fired_at, released_at, fired_reason, released_reason,
	observed_cost_usd FROM session_budgets`

func (s *Store) ListArmedBudgets(ctx context.Context) ([]*budget.Record, error) {
	return s.listBudgets(ctx, ` WHERE state = 'armed' ORDER BY root_session_id`)
}

// StopFiredBudgetRoot closes root input admission only while its budget is fired.
// A prior release or another stop owner leaves the root untouched.
func (s *Store) StopFiredBudgetRoot(ctx context.Context, rootID int64) (bool, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE sessions SET status = 'stopping', updated_at = ?
		WHERE id = ? AND parent_id = 0 AND killed_at IS NULL
			AND status NOT IN ('stopping', 'terminating', 'killed')
			AND EXISTS (SELECT 1 FROM session_budgets b WHERE b.root_session_id = sessions.id
				AND b.state = 'fired')`, time.Now().UTC(), rootID)
	if err != nil {
		return false, fmt.Errorf("stop fired budget root: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("stop fired budget root rows affected: %w", err)
	}

	return affected == 1, nil
}

func (s *Store) FireBudget(
	ctx context.Context,
	rootID, generation int64,
	reason string,
	observedCost float64,
	content string,
) (*budget.Record, *sessionwire.OutputCommit, error) {
	if rootID <= 0 || generation <= 0 || (reason != "cost" && reason != "duration") || content == "" ||
		observedCost < 0 || math.IsNaN(observedCost) || math.IsInf(observedCost, 0) {
		return nil, nil, budget.ErrConflict
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("begin fire budget: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	err = requireOutputRoot(ctx, tx, rootID)
	if err != nil {
		return nil, nil, err
	}

	record, commit, err := fireBudgetTx(ctx, tx, rootID, generation, reason, observedCost, content)
	if err != nil {
		return nil, nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit fire budget: %w", err)
	}

	if commit != nil && commit.Existing {
		return record, commit, nil
	}

	fired, err := s.Get(ctx, rootID)

	return fired, commit, err
}

// ObserveBudget is the single-transaction admission observation: it reads the
// budget, computes the crossing from the in-transaction tree cost and, on a
// crossing, fires within the same writer serialization — no read-then-CAS gap.
func (s *Store) ObserveBudget(
	ctx context.Context,
	rootID int64,
	observedAt time.Time,
	assistantText string,
) (*budget.Record, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, fmt.Errorf("begin budget observation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	record, err := scanBudget(tx.QueryRowContext(ctx, budgetSelect+` WHERE root_session_id = ?`, rootID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("load observed budget: %w", err)
	}

	if record.State != budget.Armed {
		return record, record.State == budget.Fired, nil
	}

	reason, delta, err := budgetCrossing(ctx, tx, record, observedAt)
	if err != nil {
		return nil, false, err
	}

	if reason == "" {
		return record, false, nil
	}

	content := fmt.Sprintf(
		"Budget checkpoint reached (%s). Persisted cost: $%.6f. The limiter is no longer armed.", reason, delta,
	)
	if assistantText != "" {
		content = assistantText + "\n\n" + content
	}

	err = requireOutputRoot(ctx, tx, rootID)
	if err != nil {
		return nil, false, err
	}

	fired, _, err := fireBudgetTx(ctx, tx, rootID, record.Generation, reason, delta, content)
	if err != nil {
		return nil, false, err
	}

	if err := tx.Commit(); err != nil {
		return nil, false, fmt.Errorf("commit budget observation: %w", err)
	}

	if fired == nil {
		fired, err = s.Get(ctx, rootID)
		if err != nil {
			return nil, false, err
		}
	}

	return fired, true, nil
}

func (s *Store) ReleaseBudget(
	ctx context.Context,
	rootID, generation int64,
	reason string,
) (*budget.Record, error) {
	if !validBudgetReleaseReason(reason) {
		return nil, budget.ErrConflict
	}

	result, err := s.db.ExecContext(ctx, `UPDATE session_budgets SET state = 'released', released_at = ?,
		released_reason = ? WHERE root_session_id = ? AND generation = ?
			AND state IN ('armed', 'fired')`,
		time.Now().UTC(), reason, rootID, generation)
	if err != nil {
		return nil, fmt.Errorf("release budget: %w", err)
	}

	affected, _ := result.RowsAffected()
	if affected == 0 {
		existing, loadErr := s.Get(ctx, rootID)
		if loadErr == nil && existing.Generation == generation && existing.State == budget.Released &&
			existing.ReleasedReason == reason {
			return existing, nil
		}

		return nil, budget.ErrConflict
	}

	return s.Get(ctx, rootID)
}

// fireBudgetTx CASes armed→fired and inserts the checkpoint inside the caller's
// transaction; a duplicate observer receives the existing generation instead of
// a second fire. The caller owns the commit.
func fireBudgetTx(
	ctx context.Context,
	tx *sql.Tx,
	rootID, generation int64,
	reason string,
	observedCost float64,
	content string,
) (*budget.Record, *sessionwire.OutputCommit, error) {
	now := time.Now().UTC()

	result, err := tx.ExecContext(ctx, `UPDATE session_budgets SET state = 'fired', fired_at = ?,
		fired_reason = ?, observed_cost_usd = ?
		WHERE root_session_id = ? AND generation = ? AND state = 'armed'`,
		now, reason, observedCost, rootID, generation)
	if err != nil {
		return nil, nil, fmt.Errorf("fire budget: %w", err)
	}

	affected, _ := result.RowsAffected()
	if affected == 0 {
		existing, loadErr := scanBudget(tx.QueryRowContext(ctx, budgetSelect+
			` WHERE root_session_id = ? AND generation = ?`, rootID, generation))
		if loadErr != nil || existing.State != budget.Fired {
			return nil, nil, budget.ErrConflict
		}

		commit, commitErr := budgetOutputByKey(ctx, tx, rootID, generation)
		if commitErr != nil {
			return nil, nil, commitErr
		}

		return existing, commit, nil
	}

	key := fmt.Sprintf("budget:%d:checkpoint", generation)

	commit, err := insertOutputTx(ctx, tx, OutputDraft{
		SessionID: rootID, Type: sessionwire.OutputMessage,
		Content: content, SourceKey: key, CreatedAt: now, ReleasesInput: true,
	}, sessionwire.CommitLifecycle)
	if err != nil {
		return nil, nil, err
	}

	return nil, commit, nil
}

func scanBudget(row interface{ Scan(...any) error }) (*budget.Record, error) {
	var record budget.Record
	var cost sql.NullFloat64
	var duration sql.NullInt64
	var firedAt, releasedAt sql.NullTime
	var observed sql.NullFloat64

	err := row.Scan(&record.RootSessionID, &record.State, &record.Generation, &record.ArmedAt,
		&record.BaselineCostUSD, &cost, &duration, &firedAt, &releasedAt, &record.FiredReason,
		&record.ReleasedReason, &observed)
	if err != nil {
		return nil, err
	}

	if cost.Valid {
		record.CostLimitUSD = &cost.Float64
	}

	if duration.Valid {
		record.DurationSeconds = &duration.Int64
	}

	if firedAt.Valid {
		record.FiredAt = &firedAt.Time
	}

	if releasedAt.Valid {
		record.ReleasedAt = &releasedAt.Time
	}

	if observed.Valid {
		record.ObservedCostUSD = &observed.Float64
	}

	return &record, nil
}

func budgetOutputByKey(
	ctx context.Context,
	tx *sql.Tx,
	rootID, generation int64,
) (*sessionwire.OutputCommit, error) {
	var id int64

	err := tx.QueryRowContext(ctx, `SELECT id
		FROM session_outbox WHERE session_id = ? AND source_key = ?`,
		rootID, fmt.Sprintf("budget:%d:checkpoint", generation)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrOutputConflict
	}

	if err != nil {
		return nil, fmt.Errorf("load budget checkpoint output: %w", err)
	}

	return &sessionwire.OutputCommit{OutputID: id, Existing: true}, nil
}

func (s *Store) listBudgets(ctx context.Context, suffix string) ([]*budget.Record, error) {
	rows, err := s.db.QueryContext(ctx, budgetSelect+suffix)
	if err != nil {
		return nil, fmt.Errorf("list budgets: %w", err)
	}
	defer rows.Close()

	var records []*budget.Record

	for rows.Next() {
		record, scanErr := scanBudget(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan budget: %w", scanErr)
		}

		records = append(records, record)
	}

	return records, rows.Err()
}

func validBudgetReleaseReason(reason string) bool {
	switch reason {
	case "cleared", "resumed", "completed", "error", "stopped", "killed", "replaced":
		return true
	default:
		return false
	}
}
