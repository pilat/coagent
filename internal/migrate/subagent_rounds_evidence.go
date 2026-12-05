package migrate

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"
)

const (
	roundsInputsQuery = `SELECT id, source, COALESCE(accepted_message_id, 0), resolved_at FROM session_inbox
		WHERE session_id = ? AND state = 'accepted' AND accepted_message_id IS NOT NULL
		UNION ALL SELECT id, source, 0, NULL FROM session_inbox WHERE session_id = ? AND state = 'pending'
		ORDER BY id`
	roundsDeliveryQuery = `SELECT id, delivery_key, raw_content, received_at FROM session_inbox
		WHERE session_id = ? AND delivery_key IN (?, ?)`
	roundsContentQuery = `SELECT raw_content FROM session_inbox WHERE id = ?`
	roundsTaskQuery    = `SELECT id, tool_calls FROM messages WHERE session_id = ? AND id < ? AND role = 'assistant'
		AND tool_calls IS NOT NULL AND instr(tool_calls, ?) > 0 ORDER BY id DESC LIMIT 1`
	roundsSendsQuery = `SELECT id, tool_calls FROM messages WHERE session_id = ? AND id < ? AND role = 'assistant'
		AND tool_calls IS NOT NULL AND instr(tool_calls, '"send_to_subagent"') > 0 ORDER BY id DESC`
	roundsInsertQuery = `INSERT INTO subagent_rounds (child_id, seq, blocking, backfilled, start_kind, started_at,
		start_input_id, from_message_id, end_state, outcome, ended_at, delivered_at, delivered_input_id)
		VALUES (?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
)

// roundsInput is one inbox row the backfill reads as evidence.
type roundsInput struct {
	id, accepted int64
	source       string
	key, content string
	received     time.Time
	resolved     sql.NullTime
}

// roundsEvidence runs index-seek queries per link; it never scans a whole table.
type roundsEvidence struct {
	tx       *sql.Tx
	parentOf map[int64]int64
}

//nolint:tagliatelle // llmwire.ToolCall persists these keys verbatim.
type storedToolCall struct {
	ID        string          `json:"ID"`
	Name      string          `json:"Name"`
	Arguments json.RawMessage `json:"Arguments"`
}

// backfillRounds backfills every link inside the migration transaction.
func backfillRounds(ctx context.Context, tx *sql.Tx, links []roundsLink) error {
	e := &roundsEvidence{tx: tx, parentOf: make(map[int64]int64, len(links))}
	for _, link := range links {
		e.parentOf[link.child] = link.parent
	}

	for _, link := range links {
		if err := e.backfillLink(ctx, link); err != nil {
			return fmt.Errorf("backfill rounds of subagent %d: %w", link.child, err)
		}
	}

	return nil
}

// childInputs lists the child's accepted and pending inbox rows in id order.
func (e *roundsEvidence) childInputs(ctx context.Context, child int64) ([]roundsInput, error) {
	rows, err := e.tx.QueryContext(ctx, roundsInputsQuery, child, child)
	if err != nil {
		return nil, fmt.Errorf("list child inputs: %w", err)
	}
	defer rows.Close()

	var inputs []roundsInput

	for rows.Next() {
		var in roundsInput
		if err := rows.Scan(&in.id, &in.source, &in.accepted, &in.resolved); err != nil {
			return nil, fmt.Errorf("scan child input: %w", err)
		}

		inputs = append(inputs, in)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate child inputs: %w", err)
	}

	return inputs, nil
}

// deliveries finds the parent's result row of each round, indexed by seq; nil when it was never delivered or
// was suppressed.
func (e *roundsEvidence) deliveries(ctx context.Context, link roundsLink) ([]*roundsInput, error) {
	deliveries := make([]*roundsInput, link.rounds+1)

	for seq := int64(1); seq <= link.rounds; seq++ {
		key := strconv.FormatInt(link.child, 10) + ":" + strconv.FormatInt(seq, 10)

		var in roundsInput

		err := e.tx.QueryRowContext(ctx, roundsDeliveryQuery, link.parent, "task:"+key, "subagent:"+key).
			Scan(&in.id, &in.key, &in.content, &in.received)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}

		if err != nil {
			return nil, fmt.Errorf("load round %d delivery: %w", seq, err)
		}

		deliveries[seq] = &in
	}

	return deliveries, nil
}

// firstAcceptedAfter finds the next round's opening: Finalize refuses while input is pending,
// so the first input accepted after the previous delivery opened it.
func firstAcceptedAfter(inputs []roundsInput, previous *roundsInput) *roundsInput {
	for i := range inputs {
		if inputs[i].resolved.Valid && inputs[i].resolved.Time.After(previous.received) {
			return &inputs[i]
		}
	}

	return nil
}

// taskCall finds the parent's message carrying the spawn call, bounded by the child's first message.
func (e *roundsEvidence) taskCall(ctx context.Context, link roundsLink) (int64, bool, bool, error) {
	before := int64(1) << 62
	if link.firstMessage.Valid {
		before = link.firstMessage.Int64
	}

	var id int64

	var raw string

	err := e.tx.QueryRowContext(ctx, roundsTaskQuery, link.parent, before, `"ID":"`+link.callID+`"`).Scan(&id, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, false, nil
	}

	if err != nil {
		return 0, false, false, fmt.Errorf("find task call: %w", err)
	}

	for _, call := range decodeStoredCalls(raw) {
		if call.ID != link.callID || call.Name != "task" {
			continue
		}

		var args struct {
			Background bool `json:"background"`
		}
		if json.Unmarshal(callArguments(call.Arguments), &args) == nil {
			return id, args.Background, true, nil
		}
	}

	return id, false, false, nil
}

// followUpCall finds the newest send_to_subagent call to child with the opening's text, nearest ancestor first.
func (e *roundsEvidence) followUpCall(ctx context.Context, child int64, opening roundsInput) (int64, error) {
	if err := e.tx.QueryRowContext(ctx, roundsContentQuery, opening.id).Scan(&opening.content); err != nil {
		return 0, fmt.Errorf("load follow-up text: %w", err)
	}

	for caller := e.parentOf[child]; caller != 0; caller = e.parentOf[caller] {
		id, err := e.sendCallIn(ctx, caller, child, opening)
		if id != 0 || err != nil {
			return id, err
		}
	}

	return 0, nil
}

func (e *roundsEvidence) sendCallIn(ctx context.Context, caller, child int64, opening roundsInput) (int64, error) {
	rows, err := e.tx.QueryContext(ctx, roundsSendsQuery, caller, opening.accepted)
	if err != nil {
		return 0, fmt.Errorf("list send calls: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id int64

		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return 0, fmt.Errorf("scan send call: %w", err)
		}

		for _, call := range decodeStoredCalls(raw) {
			var args struct {
				ID      json.Number `json:"id"`
				Message string      `json:"message"`
			}
			if call.Name == "send_to_subagent" && json.Unmarshal(callArguments(call.Arguments), &args) == nil &&
				args.ID.String() == strconv.FormatInt(child, 10) && args.Message == opening.content {
				return id, nil
			}
		}
	}

	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate send calls: %w", err)
	}

	return 0, nil
}

func decodeStoredCalls(raw string) []storedToolCall {
	var calls []storedToolCall
	if json.Unmarshal([]byte(raw), &calls) != nil {
		return nil
	}

	return calls
}

// callArguments accepts the base64 string []byte arguments marshal to, and a raw JSON object.
func callArguments(raw json.RawMessage) []byte {
	var encoded string
	if json.Unmarshal(raw, &encoded) != nil {
		return raw
	}

	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return []byte(encoded)
	}

	return decoded
}
