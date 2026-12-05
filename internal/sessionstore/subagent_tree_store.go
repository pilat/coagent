package sessionstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const subagentResultPreviewRunes = 200

// SubagentNode is one subagent of a root as the subagent link ledger records it.
type SubagentNode struct {
	SessionID     int64
	ParentID      int64
	Depth         int
	Description   string
	AgentType     string
	Model         string
	LinkState     string
	Blocking      bool
	Killed        bool
	CreatedAt     time.Time
	ResultPreview string
	Rounds        []SubagentRound
	// LatestToolCalls is a running subagent's newest stored tool calls, raw; empty otherwise.
	LatestToolCalls string
}

// SubagentRound is one recorded round, its anchors resolved against the parent's conversation.
// A zero anchor or nil time means it is unknown or does not apply.
type SubagentRound struct {
	Seq           int64
	Blocking      bool
	Backfilled    bool
	StartKind     string
	StartedAt     *time.Time
	FromSessionID int64
	FromOutputID  int64
	FromRound     int64
	EndState      string
	Outcome       string
	EndedAt       *time.Time
	DeliveredAt   *time.Time
	ToOutputID    int64
	ToRound       int64
}

// SubagentTree lists every subagent of rootID at all depths, oldest first, each with its rounds.
func (s *Store) SubagentTree(ctx context.Context, rootID int64) ([]SubagentNode, error) {
	nodes, err := s.subagentNodes(ctx, rootID)
	if err != nil || len(nodes) == 0 {
		return nodes, err
	}

	rounds, err := s.subagentRounds(ctx, rootID)
	if err != nil {
		return nil, err
	}

	outputs, err := s.rootMessageOutputs(ctx, rootID)
	if err != nil {
		return nil, err
	}

	anchors := roundAnchors{rootID: rootID, rounds: rounds, outputs: outputs}
	for i := range nodes {
		nodes[i].Rounds = anchors.resolve(nodes[i].SessionID, nodes[i].ParentID)
		if len(nodes[i].Rounds) > 0 && nodes[i].Rounds[0].StartedAt != nil {
			nodes[i].CreatedAt = *nodes[i].Rounds[0].StartedAt
		}
	}

	return nodes, nil
}

func (s *Store) subagentNodes(ctx context.Context, rootID int64) ([]SubagentNode, error) {
	// Round 1 names the message carrying the spawn call, so the description costs one message read.
	rows, err := s.db.QueryContext(ctx, `SELECT links.child_id, links.parent_id, links.depth, links.state,
		links.blocking, links.created_at, substr(links.result, 1, ?), child.agent_type, COALESCE(child.model, ''),
		child.killed_at IS NOT NULL, links.task_call_id, COALESCE(call.tool_calls, ''),
		CASE WHEN links.state = 'running' THEN COALESCE((SELECT latest.tool_calls FROM messages latest
			WHERE latest.session_id = child.id AND latest.role = 'assistant' AND latest.tool_calls IS NOT NULL
			ORDER BY latest.id DESC LIMIT 1), '') ELSE '' END
		FROM sessions child JOIN subagent_links links ON links.child_id = child.id
		LEFT JOIN subagent_rounds spawn ON spawn.child_id = child.id AND spawn.seq = 1
		LEFT JOIN messages call ON call.id = spawn.from_message_id
		WHERE child.root_id = ? ORDER BY links.child_id`, subagentResultPreviewRunes, rootID)
	if err != nil {
		return nil, fmt.Errorf("load subagent tree: %w", err)
	}
	defer rows.Close()

	var nodes []SubagentNode

	for rows.Next() {
		var node SubagentNode

		var created int64

		var callID, calls string
		if err := rows.Scan(&node.SessionID, &node.ParentID, &node.Depth, &node.LinkState, &node.Blocking,
			&created, &node.ResultPreview, &node.AgentType, &node.Model, &node.Killed, &callID, &calls,
			&node.LatestToolCalls); err != nil {
			return nil, fmt.Errorf("scan subagent tree: %w", err)
		}

		node.CreatedAt = time.Unix(created, 0).UTC()
		node.Description = taskDescription(calls, callID)
		nodes = append(nodes, node)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subagent tree: %w", err)
	}

	return nodes, nil
}

// taskDescription reads the description of call callID from a message's stored tool calls.
func taskDescription(calls, callID string) string {
	//nolint:tagliatelle // llmwire.ToolCall persists these keys verbatim.
	var decoded []struct {
		ID        string `json:"ID"`
		Arguments []byte `json:"Arguments"`
	}
	if calls == "" || json.Unmarshal([]byte(calls), &decoded) != nil {
		return ""
	}

	for _, call := range decoded {
		var args struct {
			Description string `json:"description"`
		}
		if call.ID == callID && json.Unmarshal(call.Arguments, &args) == nil {
			return strings.Join(strings.Fields(args.Description), " ")
		}
	}

	return ""
}

// rootMessageOutputs loads the root's message-keyed output rows as (output id, message id) pairs.
func (s *Store) rootMessageOutputs(ctx context.Context, rootID int64) ([]messageOutput, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, CAST(substr(source_key, 9) AS INTEGER) FROM session_outbox
		WHERE session_id = ? AND source_key >= 'message:' AND source_key < 'message;'`, rootID)
	if err != nil {
		return nil, fmt.Errorf("load root message outputs: %w", err)
	}
	defer rows.Close()

	var outputs []messageOutput

	for rows.Next() {
		var output messageOutput
		if err := rows.Scan(&output.id, &output.message); err != nil {
			return nil, fmt.Errorf("scan root message output: %w", err)
		}

		outputs = append(outputs, output)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate root message outputs: %w", err)
	}

	return outputs, nil
}

func (s *Store) subagentRounds(ctx context.Context, rootID int64) (map[int64][]roundRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT r.child_id, r.seq, r.blocking, r.backfilled, r.start_kind,
		r.started_at, COALESCE(r.end_state, ''), r.outcome, r.ended_at, r.delivered_at,
		COALESCE(call.session_id, 0), COALESCE(r.from_message_id, 0),
		COALESCE(opening.accepted_message_id, 0), COALESCE(result.accepted_message_id, 0)
		FROM sessions child JOIN subagent_rounds r ON r.child_id = child.id
		LEFT JOIN messages call ON call.id = r.from_message_id
		LEFT JOIN session_inbox opening ON opening.id = r.start_input_id
		LEFT JOIN session_inbox result ON result.id = r.delivered_input_id
		WHERE child.root_id = ? ORDER BY r.child_id, r.seq`, rootID)
	if err != nil {
		return nil, fmt.Errorf("load subagent rounds: %w", err)
	}
	defer rows.Close()

	rounds := make(map[int64][]roundRow)

	for rows.Next() {
		var row roundRow

		var child int64

		var started, ended, delivered sql.NullInt64
		if err := rows.Scan(&child, &row.Seq, &row.Blocking, &row.Backfilled, &row.StartKind, &started,
			&row.EndState, &row.Outcome, &ended, &delivered, &row.FromSessionID, &row.fromMessage,
			&row.openingMessage, &row.resultMessage); err != nil {
			return nil, fmt.Errorf("scan subagent round: %w", err)
		}

		row.StartedAt, row.EndedAt, row.DeliveredAt = unixMilli(started), unixMilli(ended), unixMilli(delivered)
		rounds[child] = append(rounds[child], row)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subagent rounds: %w", err)
	}

	return rounds, nil
}

func unixMilli(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}

	t := time.UnixMilli(v.Int64).UTC()

	return &t
}
