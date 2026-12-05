package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/pressly/goose/v3"
)

const (
	roundUnrecorded = "unrecorded"
	sourceAgent     = "agent"
	stateCompleted  = "completed"
	stateError      = "error"
	stateKilled     = "killed"
)

// roundsLink is one subagent_links row with the child facts its backfill reads.
type roundsLink struct {
	parent, child, rounds int64
	callID, state         string
	outcome               string
	blocking              bool
	deliveredAt           sql.NullInt64
	childCreated          sql.NullTime
	killedAt              sql.NullTime
	firstMessage          sql.NullInt64
}

// backfilledRound is one subagent_rounds row; an invalid field stays NULL because nothing proves it.
type backfilledRound struct {
	blocking       bool
	kind           string
	startedAt      sql.NullInt64
	startInput     sql.NullInt64
	fromMessage    sql.NullInt64
	endState       sql.NullString
	outcome        string
	endedAt        sql.NullInt64
	deliveredAt    sql.NullInt64
	deliveredInput sql.NullInt64
}

func subagentRoundsBackfillMigration() *goose.Migration {
	return goose.NewGoMigration(56, &goose.GoFunc{RunDB: backfillSubagentRounds}, nil)
}

// backfillSubagentRounds rebuilds every link's rounds from durable evidence and marks the rest unrecorded.
func backfillSubagentRounds(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin subagent rounds backfill: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Only this migration writes backfilled rows, so a rerun after a lost version record starts clean.
	if _, err := tx.ExecContext(ctx, `DELETE FROM subagent_rounds WHERE backfilled = 1`); err != nil {
		return fmt.Errorf("clear backfilled rounds: %w", err)
	}

	links, err := loadRoundsLinks(ctx, tx)
	if err != nil {
		return err
	}

	if err := backfillRounds(ctx, tx, links); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit subagent rounds backfill: %w", err)
	}

	return nil
}

func loadRoundsLinks(ctx context.Context, tx *sql.Tx) ([]roundsLink, error) {
	rows, err := tx.QueryContext(ctx, `SELECT l.parent_id, l.child_id, l.activation_seq, l.task_call_id,
		l.state, l.outcome, l.blocking, l.delivered_at, child.created_at, child.killed_at,
		(SELECT id FROM messages WHERE session_id = l.child_id ORDER BY id LIMIT 1)
		FROM subagent_links l JOIN sessions child ON child.id = l.child_id ORDER BY l.child_id`)
	if err != nil {
		return nil, fmt.Errorf("list subagent links: %w", err)
	}
	defer rows.Close()

	var links []roundsLink

	for rows.Next() {
		var l roundsLink
		if err := rows.Scan(&l.parent, &l.child, &l.rounds, &l.callID, &l.state, &l.outcome, &l.blocking,
			&l.deliveredAt, &l.childCreated, &l.killedAt, &l.firstMessage); err != nil {
			return nil, fmt.Errorf("scan subagent link: %w", err)
		}

		links = append(links, l)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subagent links: %w", err)
	}

	return links, nil
}

func (e *roundsEvidence) backfillLink(ctx context.Context, link roundsLink) error {
	inputs, err := e.childInputs(ctx, link.child)
	if err != nil {
		return err
	}

	deliveries, err := e.deliveries(ctx, link)
	if err != nil {
		return err
	}

	for seq := int64(1); seq <= link.rounds; seq++ {
		round, err := e.roundStart(ctx, link, seq, inputs, deliveries)
		if err != nil {
			return err
		}

		endRound(&round, link, seq, deliveries[seq])

		if _, err := e.tx.ExecContext(
			ctx,
			roundsInsertQuery,
			link.child,
			seq,
			round.blocking,
			round.kind,
			round.startedAt,
			round.startInput,
			round.fromMessage,
			round.endState,
			round.outcome,
			round.endedAt,
			round.deliveredAt,
			round.deliveredInput,
		); err != nil {
			return fmt.Errorf("insert round %d: %w", seq, err)
		}
	}

	return nil
}

// roundStart rebuilds how round seq opened; a round after an undelivered one has no separating fact.
func (e *roundsEvidence) roundStart(
	ctx context.Context, link roundsLink, seq int64, inputs []roundsInput, deliveries []*roundsInput,
) (backfilledRound, error) {
	if seq == 1 {
		return e.spawnRound(ctx, link, inputs, deliveries[1])
	}

	round := backfilledRound{kind: roundUnrecorded}

	previous := deliveries[seq-1]
	if previous == nil {
		return round, nil
	}

	opening := firstAcceptedAfter(inputs, previous)
	if opening == nil {
		return round, nil
	}

	round.kind, round.startInput = "wake", validID(opening.id)

	if opening.source != sourceAgent && opening.source != "user" {
		return round, nil
	}

	round.kind = "follow_up"
	if opening.source != sourceAgent {
		return round, nil
	}

	from, err := e.followUpCall(ctx, link.child, *opening)
	round.fromMessage = validID(from)

	return round, err
}

func (e *roundsEvidence) spawnRound(
	ctx context.Context, link roundsLink, inputs []roundsInput, delivered *roundsInput,
) (backfilledRound, error) {
	round := backfilledRound{kind: "spawn"}
	if link.childCreated.Valid {
		round.startedAt = validID(link.childCreated.Time.UnixMilli())
	}

	if len(inputs) > 0 && inputs[0].source == sourceAgent {
		round.startInput = validID(inputs[0].id)
	}

	message, background, known, err := e.taskCall(ctx, link)
	if err != nil {
		return round, err
	}

	round.fromMessage = validID(message)

	switch {
	case known:
		round.blocking = !background
	case delivered != nil:
		round.blocking = strings.HasPrefix(delivered.key, "task:")
	default:
		// MakeStoppedLinkResumable clears blocking, so only an unstopped single-round link keeps its spawn mode.
		round.blocking = link.rounds == 1 && link.state != "stopped" && link.blocking
	}

	return round, nil
}

// endRound fills the end of round seq: the current round from the link, past rounds from their result envelope.
func endRound(round *backfilledRound, link roundsLink, seq int64, delivered *roundsInput) {
	// An open round has no end facts, even where a legacy link kept a stale delivery time.
	if seq == link.rounds && (link.state == "spawned" || link.state == "running") {
		return
	}

	if delivered != nil && (seq < link.rounds || link.deliveredAt.Valid) {
		round.deliveredAt = validID(delivered.received.UnixMilli())
		round.deliveredInput = validID(delivered.id)
	}

	if seq < link.rounds {
		round.endState = sql.NullString{String: roundUnrecorded, Valid: true}
		if delivered != nil {
			round.endState.String, round.outcome = envelopeEnd(delivered, link.child)
		}

		return
	}

	// Legacy links carry outcomes and states outside the vocabulary; those are not recorded, not copied.
	round.endState = sql.NullString{String: roundUnrecorded, Valid: true}
	if slices.Contains([]string{stateCompleted, stateError, "stopped", stateKilled}, link.state) {
		round.endState.String = link.state
	}

	if slices.Contains([]string{stateCompleted, stateError, stateKilled, "incomplete"}, link.outcome) {
		round.outcome = link.outcome
	}

	if link.state == stateKilled && link.killedAt.Valid {
		round.endedAt = validID(link.killedAt.Time.UnixMilli())
	}

	if delivered == nil && link.deliveredAt.Valid {
		round.deliveredAt = validID(link.deliveredAt.Int64 * 1000)
	}
}

// envelopeEnd reads a past round's end from the host-authored result it delivered.
func envelopeEnd(delivered *roundsInput, child int64) (string, string) {
	var outcome string

	if rest, ok := strings.CutPrefix(delivered.content, "Subagent #"+strconv.FormatInt(child, 10)+" "); ok {
		outcome, _, _ = strings.Cut(rest, " (")
	}

	for line := range strings.SplitSeq(delivered.content, "\n") {
		if value, ok := strings.CutPrefix(line, "outcome: "); ok && outcome == "" {
			outcome = value
		}
	}

	switch outcome {
	case stateCompleted, stateError, stateKilled:
		return outcome, outcome
	case "incomplete":
		// An incomplete outcome ends either completed or error; the envelope does not say which.
		return roundUnrecorded, outcome
	default:
		return roundUnrecorded, ""
	}
}

func validID(v int64) sql.NullInt64 {
	return sql.NullInt64{Int64: v, Valid: v != 0}
}
