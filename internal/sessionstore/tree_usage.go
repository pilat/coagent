package sessionstore

import (
	"context"
	"database/sql"
	"fmt"
)

// treeUsage is a root tree's summed message usage through message id through.
type treeUsage struct {
	through                                   int64
	prompt, completion, cacheRead, cacheWrite int
	cost                                      float64
}

// captureTreeUsage adds only messages newer than the remembered sum; message usage is never rewritten or deleted.
func (s *Store) captureTreeUsage(ctx context.Context, tx *sql.Tx, facts *ProgressFacts) error {
	s.usageMu.Lock()
	usage := s.treeUsage[facts.RootID]
	s.usageMu.Unlock()

	var delta treeUsage

	var through sql.NullInt64

	if err := tx.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(json_extract(messages.usage, '$.promptTokens')), 0),
		COALESCE(SUM(json_extract(messages.usage, '$.completionTokens')), 0),
		COALESCE(SUM(json_extract(messages.usage, '$.cacheTokens')), 0),
		COALESCE(SUM(json_extract(messages.usage, '$.cacheWriteTokens')), 0),
		COALESCE(SUM(messages.cost_usd), 0), MAX(messages.id)
		FROM sessions JOIN messages ON messages.session_id = sessions.id
		WHERE (sessions.id = ? OR sessions.root_id = ?) AND messages.id > ?`,
		facts.RootID, facts.RootID, usage.through).
		Scan(&delta.prompt, &delta.completion, &delta.cacheRead, &delta.cacheWrite, &delta.cost, &through); err != nil {
		return fmt.Errorf("load progress tree usage: %w", err)
	}

	if through.Valid {
		usage = treeUsage{
			through: through.Int64, prompt: usage.prompt + delta.prompt,
			completion: usage.completion + delta.completion, cacheRead: usage.cacheRead + delta.cacheRead,
			cacheWrite: usage.cacheWrite + delta.cacheWrite, cost: usage.cost + delta.cost,
		}

		s.usageMu.Lock()
		if s.treeUsage[facts.RootID].through < usage.through {
			s.treeUsage[facts.RootID] = usage
		}
		s.usageMu.Unlock()
	}

	facts.PromptTokens, facts.CompletionTokens = usage.prompt, usage.completion
	facts.CacheReadTokens, facts.CacheWriteTokens, facts.CostUSD = usage.cacheRead, usage.cacheWrite, usage.cost

	return nil
}

// ActiveMessagesMark changes whenever a session's active transcript changes: appends raise newest, compaction
// lowers count, and a compaction that also appends raises newest.
func (s *Store) ActiveMessagesMark(ctx context.Context, sessionID int64) (int64, int64, error) {
	var count, newest int64

	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(id), 0) FROM messages
		WHERE session_id = ? AND compacted_at IS NULL`, sessionID).Scan(&count, &newest)
	if err != nil {
		return 0, 0, fmt.Errorf("load active messages mark: %w", err)
	}

	return count, newest, nil
}
