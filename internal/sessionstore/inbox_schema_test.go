package sessionstore_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/transcript"
)

func TestSessionInboxSchema_ResolutionTruthTable(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	rec := sessionstoretest.BareRoot(t, sDB(store), projectID, "model", "", nil)
	messageID, err := appendMessage(ctx, store, rec, &transcript.Message{Role: "user", Content: "accepted"})
	require.NoError(t, err)
	now := time.Now().UTC()

	tests := []struct {
		name      string
		source    string
		content   string
		state     string
		resolved  any
		reason    any
		messageID any
		wantErr   bool
	}{
		{name: "pending", source: "user", content: "x", state: "pending"},
		{name: "pending process", source: "process", content: "x", state: "pending"},
		{name: "pending subagent", source: "subagent", content: "x", state: "pending"},
		{name: "accepted", source: "agent", content: "x", state: "accepted", resolved: now, messageID: messageID},
		{name: "handled", source: "user", content: "/status", state: "handled", resolved: now, reason: "status"},
		{name: "rejected", source: "user", content: "x", state: "rejected", resolved: now, reason: "bad"},
		{name: "cancelled", source: "agent", content: "x", state: "cancelled", resolved: now, reason: "stop"},
		{name: "bad source", source: "system", content: "x", state: "pending", wantErr: true},
		{name: "empty content", source: "user", content: "", state: "pending", wantErr: true},
		{name: "pending resolved", source: "user", content: "x", state: "pending", resolved: now, wantErr: true},
		{name: "accepted no message", source: "user", content: "x", state: "accepted", resolved: now, wantErr: true},
		{
			name: "accepted reason", source: "user", content: "x", state: "accepted",
			resolved: now, reason: "no", messageID: messageID, wantErr: true,
		},
		{name: "rejected no reason", source: "user", content: "x", state: "rejected", resolved: now, wantErr: true},
		{name: "handled no reason", source: "user", content: "x", state: "handled", resolved: now, wantErr: true},
		{
			name: "cancelled has message", source: "user", content: "x", state: "cancelled",
			resolved: now, reason: "stop", messageID: messageID, wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := db.ExecContext(ctx, `
				INSERT INTO session_inbox
					(session_id, source, raw_content, received_at, state, resolved_at, resolution_reason, accepted_message_id)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				rec, tt.source, tt.content, now, tt.state, tt.resolved, tt.reason, tt.messageID,
			)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestSessionInboxSchema_PendingIndex(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	sessionstoretest.BareRoot(t, sDB(store), projectID, "model", "", nil)

	var indexSQL sql.NullString
	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT sql FROM sqlite_master
		WHERE type = 'index' AND name = 'idx_session_inbox_pending_fifo'`,
	).Scan(&indexSQL))
	assert.Contains(t, indexSQL.String, "session_id, id")
	assert.Contains(t, indexSQL.String, "state = 'pending'")
}

func TestSessionInboxSchema_AcceptedIndex(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	_, db, _ := newTestStore(t)

	var indexSQL sql.NullString
	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT sql FROM sqlite_master
		WHERE type = 'index' AND name = 'idx_session_inbox_accepted_session'`,
	).Scan(&indexSQL))
	assert.Contains(t, indexSQL.String, "session_id, id")
	assert.Contains(t, indexSQL.String, "state = 'accepted'")
	assert.Contains(t, indexSQL.String, "accepted_message_id IS NOT NULL")
}

func TestSessionOutboxSchema_SessionTailIndex(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	record := sessionstoretest.BareRoot(t, sDB(store), projectID, "model", "", map[string]any{})
	_, err := store.EnqueueOutput(ctx, sessionstore.OutputDraft{
		SessionID: record, Type: sessionwire.OutputMessage, Content: "logged",
	})
	require.NoError(t, err)

	rows, err := db.QueryContext(ctx, `EXPLAIN QUERY PLAN
		SELECT id FROM session_outbox
		WHERE session_id = ? AND id > ?
		ORDER BY id LIMIT 100`, record, 0)
	require.NoError(t, err)
	defer rows.Close()

	var details []string
	for rows.Next() {
		var id, parent, ignored int
		var detail string
		require.NoError(t, rows.Scan(&id, &parent, &ignored, &detail))
		details = append(details, detail)
	}
	require.NoError(t, rows.Err())
	assert.Contains(
		t,
		details,
		"SEARCH session_outbox USING COVERING INDEX idx_session_outbox_session_id (session_id=? AND id>?)",
	)
}

func TestSubagentLinkSchema_ActivationSequenceStartsAtOne(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	parent := sessionstoretest.BareRoot(t, sDB(store), projectID, "model", "", nil)
	childID, err := subagent.NewStore(db, store).Create(ctx, subagent.Create{
		ProjectID: projectID, ParentID: parent, RootID: parent,
		Model: "model", TaskCallID: "task-1", State: "spawned",
	})
	require.NoError(t, err)

	var activationSeq int64
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT activation_seq FROM subagent_links WHERE child_id = ?`, childID,
	).Scan(&activationSeq))
	assert.Equal(t, int64(1), activationSeq)
}
