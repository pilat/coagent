package sessionstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

// A switch to a model with no effort choice must land an empty level, not a medium
func TestUpdateSessionModelWritesTheLevelVerbatim(t *testing.T) {
	ctx := context.Background()
	store, db, projectID := newTestStore(t)

	rec := sessionstoretest.BareRoot(t, store.db, projectID, "model-a", "high", nil)

	require.NoError(t, store.UpdateSessionModel(ctx, rec, "model-b", ""))

	var raw string
	require.NoError(t,
		db.QueryRowContext(ctx, `SELECT reasoning_level FROM sessions WHERE id = ?`, rec).Scan(&raw))
	assert.Empty(t, raw)

	reloaded, err := store.GetSession(ctx, rec)
	require.NoError(t, err)
	assert.Empty(t, reloaded.ReasoningLevel, "the read path must not invent a level either")

	require.NoError(t, store.UpdateSessionModel(ctx, rec, "model-c", "low"))
	require.NoError(t,
		db.QueryRowContext(ctx, `SELECT reasoning_level FROM sessions WHERE id = ?`, rec).Scan(&raw))
	assert.Equal(t, "low", raw)
}

func TestUpdateSessionStatusRejectsMissingSession(t *testing.T) {
	store, _, _ := newTestStore(t)

	err := store.UpdateSessionStatus(context.Background(), 999_999, sessionwire.SessionStatusCompleted)
	require.Error(t, err)
	assert.ErrorContains(t, err, "session 999999 not found")
}

func TestMarkSessionKilledMarksTheTerminalStatus(t *testing.T) {
	ctx := context.Background()
	store, _, projectID := newTestStore(t)
	record := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", nil)

	require.NoError(t, store.WithTx(ctx, func(tx *sql.Tx) error { return MarkSessionKilledTx(ctx, tx, record) }))
	killed, err := store.GetSession(ctx, record)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.SessionStatusKilled, killed.Status)
	assert.NotNil(t, killed.KilledAt)
}

func TestSessionStatusRejectsUnknownVocabulary(t *testing.T) {
	store, _, projectID := newTestStore(t)
	ctx := context.Background()

	recID := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", nil)

	rec, err := store.GetSession(ctx, recID)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.SessionStatusActive, rec.Status, "returned record must match the database default")

	err = store.UpdateSessionStatus(ctx, rec.ID, sessionwire.SessionStatus("running"))
	require.ErrorContains(t, err, "invalid session status")

	reloaded, err := store.GetSession(ctx, rec.ID)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.SessionStatusActive, reloaded.Status)
}

func TestReasoningRawSurvivesReload(t *testing.T) {
	ctx := context.Background()
	store, _, projectID := newTestStore(t)

	rec := sessionstoretest.BareRoot(t, store.db, projectID, "claude-opus-5", "high", nil)

	envelope := json.RawMessage(`{"model":"claude-opus-5","payload":[{"type":"thinking","signature":"sig"}]}`)

	_, err := appendMessage(ctx, store, rec, &transcript.Message{
		Role:         "assistant",
		Content:      "thinking out loud",
		ReasoningRaw: envelope,
	})
	require.NoError(t, err)

	_, err = appendMessage(ctx, store, rec, &transcript.Message{Role: "user", Content: "next"})
	require.NoError(t, err)

	loaded, err := store.LoadActiveMessages(ctx, rec)
	require.NoError(t, err)
	require.Len(t, loaded, 2)

	assert.JSONEq(t, string(envelope), string(loaded[0].ReasoningRaw))
	assert.Nil(t, loaded[1].ReasoningRaw, "a message without reasoning stores nothing")
}

func TestAttachmentsSurviveReload(t *testing.T) {
	ctx := context.Background()
	store, _, projectID := newTestStore(t)

	rec := sessionstoretest.BareRoot(t, store.db, projectID, "claude-opus-5", "high", nil)

	refs := json.RawMessage(`[{"path":"/tmp/coagent-a1b2.png","mime":"image/png","size":1234}]`)

	_, err := appendMessage(ctx, store, rec, &transcript.Message{
		Role:        llmwire.RoleTool,
		Content:     "[/tmp/coagent-a1b2.png]",
		ToolCallID:  "call-1",
		Attachments: refs,
	})
	require.NoError(t, err)

	_, err = appendMessage(ctx, store, rec, &transcript.Message{Role: llmwire.RoleUser, Content: "next"})
	require.NoError(t, err)

	loaded, err := store.LoadActiveMessages(ctx, rec)
	require.NoError(t, err)
	require.Len(t, loaded, 2)

	assert.JSONEq(t, string(refs), string(loaded[0].Attachments))
	assert.Nil(t, loaded[1].Attachments, "a message without attachments stores nothing")
}
