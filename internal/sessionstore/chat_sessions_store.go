package sessionstore

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pilat/coagent/internal/sessionwire"
)

const (
	chatPreviewReadRunes = 400
	chatPreviewRunes     = 160
)

// newestConversationalInput walks a partial inbox index backwards; handled or rejected input is not activity.
const newestConversationalInput = `source IN ('user', 'agent') ORDER BY id DESC LIMIT 1`

// newestAsk picks the input an answer replies to: completion facts, signals and call results never ask.
const newestAsk = `source IN ('user', 'agent', 'schedule') ORDER BY id DESC LIMIT 1`

const askSenderSQL = `COALESCE(json_extract(ask.attributes, '$.` + sessionwire.InputAttributeSenderSessionID + `'), 0),
		COALESCE(json_extract(ask.attributes, '$.` + sessionwire.InputAttributeSenderApp + `'), '')`

const quietEndedRunSQL = `s.status NOT IN ('active', 'suspended', 'stopping')
	AND s.updated_at < ?
	AND NOT EXISTS (SELECT 1 FROM session_inbox WHERE session_id = s.id AND state = 'pending')
	AND EXISTS (SELECT 1 FROM run_blocks b JOIN runs r ON r.id = b.run_id
		WHERE b.session_id = s.id AND r.ended_at < ?)`

// ChatSessions lists live roots by their last output or conversational input.
// Quiet sessions of runs ended more than a day ago leave this list but remain readable.
func (s *Store) ChatSessions(ctx context.Context) ([]ChatSession, error) {
	rows, err := s.chatSessionRows(ctx)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []ChatSession

	for rows.Next() {
		session, err := scanChatSession(rows)
		if err != nil {
			return nil, err
		}

		sessions = append(sessions, session)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate chat session summaries: %w", err)
	}

	slices.SortFunc(sessions, compareChatSessions)

	return sessions, nil
}

// ChatDisplayName shares the root's display name across session lists and sender provenance.
func ChatDisplayName(project, title string) string {
	if title != "" {
		return project + " · " + title
	}

	return project
}

func (s *Store) chatSessionRows(ctx context.Context) (*sql.Rows, error) {
	cutoff := time.Now().UTC().Add(-24 * time.Hour)

	rows, err := s.db.QueryContext(ctx, `WITH scheduled AS MATERIALIZED (
		SELECT DISTINCT session_id FROM schedules WHERE NOT (`+SleepScheduleSQL+`)
	)
	SELECT s.id, p.name, p.work_dir, COALESCE(json_extract(s.attributes, '$.title'), ''), COALESCE(s.attributes, '{}'),
		COALESCE(s.model, ''), s.reasoning_level, COALESCE(s.status, ''), s.created_at, s.updated_at,
		s.id IN scheduled, p.chat_session_id IS s.id,
		output.id, output.type, output.source_key, substr(output.content, 1, ?), output.created_at,
		(SELECT received_at FROM session_inbox WHERE session_id = s.id AND state = 'accepted'
			AND accepted_message_id IS NOT NULL AND `+newestConversationalInput+`),
		(SELECT received_at FROM session_inbox WHERE session_id = s.id AND state = 'pending'
			AND `+newestConversationalInput+`),
		EXISTS (SELECT 1 FROM session_inbox WHERE session_id = s.id AND state = 'pending'),
		(SELECT received_at FROM session_inbox WHERE session_id = s.id AND state = 'pending'
			AND source IN ('schedule', 'agent') ORDER BY id DESC LIMIT 1),
		EXISTS (SELECT 1 FROM background_processes WHERE session_id = s.id AND state = 'running'
			AND advertised_at IS NOT NULL)
		OR EXISTS (SELECT 1 FROM subagent_links WHERE parent_id = s.id AND delivered_at IS NULL
			AND blocking = FALSE AND state IN ('spawned', 'running', 'completed', 'error'))
		OR (`+armedWaitOfSessionSQL+`),
		EXISTS (SELECT 1 FROM session_budgets WHERE root_session_id = s.id AND state = 'fired'),
		CASE WHEN s.context_baseline_model = s.model THEN s.context_baseline_prompt_tokens ELSE 0 END,
		COALESCE(ask.source, ''),
		`+askSenderSQL+`
	FROM sessions s
	JOIN projects p ON p.id = s.project_id
	LEFT JOIN session_outbox output ON output.id = (SELECT MAX(id) FROM session_outbox WHERE session_id = s.id)
	LEFT JOIN session_inbox ask ON ask.id = MAX(
		COALESCE((SELECT id FROM session_inbox WHERE session_id = s.id AND state = 'accepted'
			AND accepted_message_id IS NOT NULL AND `+newestAsk+`), 0),
		COALESCE((SELECT id FROM session_inbox WHERE session_id = s.id AND state = 'pending' AND `+newestAsk+`), 0))
	WHERE `+liveChatRootSQL+` AND NOT (`+quietEndedRunSQL+`)`, chatPreviewReadRunes, cutoff, cutoff)
	if err != nil {
		return nil, fmt.Errorf("load chat session summaries: %w", err)
	}

	return rows, nil
}

func scanChatSession(rows *sql.Rows) (ChatSession, error) {
	var session ChatSession

	var attrs string

	var created, updated time.Time

	var outputID sql.NullInt64

	var outputType, outputKey, outputContent sql.NullString

	var outputAt sql.NullTime

	var accepted, pending, errorWake any

	var ask SessionInput

	if err := rows.Scan(
		&session.ID, &session.ProjectName, &session.WorkDir, &session.Title, &attrs,
		&session.Model, &session.ReasoningLevel, &session.Status, &created, &updated,
		&session.Scheduled, &session.ProjectChat,
		&outputID, &outputType, &outputKey, &outputContent, &outputAt,
		&accepted, &pending, &session.PendingInput, &errorWake, &session.BackgroundWake, &session.BudgetFired,
		&session.ContextTokens, &ask.Source, &ask.SenderSessionID, &ask.SenderApp,
	); err != nil {
		return ChatSession{}, fmt.Errorf("scan chat session summary: %w", err)
	}

	if ask.Source != "" {
		session.LastAsk = &ask
	}

	session.Name = ChatDisplayName(session.ProjectName, session.Title)
	if err := json.Unmarshal([]byte(attrs), &session.Attributes); err != nil {
		return ChatSession{}, fmt.Errorf("decode session %d attributes: %w", session.ID, err)
	}

	on, _ := session.Attributes["orchestrator"].(bool)
	session.Orchestrator = on
	session.ErrorWake = untypedTime(errorWake).After(updated)

	if outputID.Valid {
		kind := sessionwire.OutputType(outputType.String)
		session.Latest = &ChatOutput{
			ID: outputID.Int64, SessionID: session.ID, Name: session.Name, Type: kind,
			Content: chatPreview(outputContent.String), CreatedAt: outputAt.Time,
			Kind: watchKind(kind, outputKey.String),
		}
	}

	session.Activity = created
	if outputID.Valid || accepted != nil || pending != nil {
		session.Activity = latest(outputAt.Time, untypedTime(accepted), untypedTime(pending))
	}

	return session, nil
}

func latest(times ...time.Time) time.Time {
	var newest time.Time

	for _, t := range times {
		if t.After(newest) {
			newest = t
		}
	}

	return newest
}

// chatPreview keeps the first non-blank line of an output row, clipped for a list.
func chatPreview(content string) string {
	for line := range strings.Lines(content) {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			continue
		}

		if utf8.RuneCountInString(line) <= chatPreviewRunes {
			return line
		}

		return string([]rune(line)[:chatPreviewRunes-1]) + "…"
	}

	return ""
}

func compareChatSessions(a, b ChatSession) int {
	if order := b.Activity.Compare(a.Activity); order != 0 {
		return order
	}

	return cmp.Compare(b.ID, a.ID)
}
