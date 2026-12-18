package sessionstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestChatFocus_ClearTransfersEveryChatAtomically(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, db, project := newTestStore(t)
	old, _, err := store.CreateRoot(ctx, RootCreate{
		ProjectID: project, Model: "model", Attributes: map[string]any{},
		Name: "test", WorkDir: "/project",
	})
	require.NoError(t, err)
	require.NoError(t, store.SetChatFocus(ctx, "owner", "one", old.ID))
	require.NoError(t, store.SetChatFocus(ctx, "owner", "two", old.ID))
	for _, chat := range []string{"one", "two"} {
		entered, err := store.EnterChat(ctx, "owner", chat, old.ID, 1)
		require.NoError(t, err)
		require.True(t, entered)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO chat_focus(manager_id, chat_id, session_id)
		VALUES ('other', 'chat', ?);
		CREATE TRIGGER fail_focus_transfer BEFORE UPDATE OF session_id ON chat_focus
		WHEN OLD.chat_id = 'two' BEGIN SELECT RAISE(ABORT, 'interrupted focus transfer'); END`, old.ID)
	require.NoError(t, err)
	input, err := enqueueInput(ctx, store, old.ID, sessionwire.InputSourceUser, "/clear")
	require.NoError(t, err)
	_, _, err = store.ReplaceRootForInput(ctx, old.ID, input.ID, "test", "/project")
	require.ErrorContains(t, err, "interrupted focus transfer")
	record, err := store.GetSession(ctx, old.ID)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.SessionStatusActive, record.Status)
	assertInputState(t, db, input.ID, sessionwire.InputStatePending)
	assertChatFocusRows(t, store, old.ID)
	var count int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions`).Scan(&count))
	assert.Equal(t, 1, count, "the successor rolls back with the focus update")
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM session_outbox`).Scan(&count))
	assert.Equal(t, 1, count, "replacement and clear outputs also roll back")
	_, err = db.ExecContext(ctx, `DROP TRIGGER fail_focus_transfer`)
	require.NoError(t, err)
	replacement, _, err := store.ReplaceRootForInput(ctx, old.ID, input.ID, "test", "/project")
	require.NoError(t, err)
	assertChatFocusRows(t, store, replacement.ID)
	for _, chat := range []string{"one", "two"} {
		_, cursor, entered, err := store.ChatCursor(ctx, "owner", chat)
		require.NoError(t, err)
		assert.Zero(t, cursor)
		assert.False(t, entered)
	}
	assertInputState(t, db, input.ID, sessionwire.InputStateHandled)
	outputs, err := store.ChatOutputs(ctx, replacement.ID, 0, 10)
	require.NoError(t, err)
	require.Len(t, outputs, 2)
	assert.Equal(t, sessionwire.OutputSessionReplaced, outputs[0].Type)
	assert.Equal(t, "Session cleared.", outputs[1].Content)
}

func assertChatFocusRows(t *testing.T, store *Store, want int64) {
	t.Helper()

	for _, key := range [][2]string{{"owner", "one"}, {"owner", "two"}, {"other", "chat"}} {
		focus, err := store.ChatFocus(t.Context(), key[0], key[1])
		require.NoError(t, err)
		assert.Equal(t, want, focus, "manager %s chat %s", key[0], key[1])
	}
}
