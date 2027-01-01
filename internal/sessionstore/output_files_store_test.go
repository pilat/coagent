package sessionstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestChatOutputs_RowsCarryTheirFile(t *testing.T) {
	t.Parallel()
	store, _, project := newTestStore(t)
	root := chatTestRoot(t, store, project)
	file := sessionwire.File{Path: "/kept/report.txt", Size: 42}
	_, err := store.Commit(t.Context(), sessionwire.Commit{
		SessionID: root.ID,
		Outputs: []sessionwire.Output{{
			Type:        sessionwire.OutputMessage,
			Content:     "📎 report.txt (42B) → /kept/report.txt",
			Key:         "tool:send:file:0",
			PersistOnly: true,
			MessageRef:  -1,
			Attributes:  map[string]any{sessionwire.OutputAttributeFile: file},
		}},
	})
	require.NoError(t, err)
	chatTestOutput(t, store, root.ID, "answer")
	check := func(rows []ChatOutput) {
		t.Helper()
		require.Len(t, rows, 2)
		assert.Equal(t, &file, rows[0].File)
		assert.Equal(t, outputKindNotice, rows[0].Kind)
		assert.Nil(t, rows[1].File)
	}

	after, err := store.ChatOutputs(t.Context(), root.ID, 0, 10)
	require.NoError(t, err)
	check(after)
	before, _, err := store.ChatOutputsBefore(t.Context(), root.ID, 0, 10)
	require.NoError(t, err)
	check(before)
	entry, _, err := store.ChatEntry(t.Context(), root.ID, 10)
	require.NoError(t, err)
	check(entry)
}

func TestOutputFile_IsTheRowsOwn(t *testing.T) {
	t.Parallel()
	store, _, project := newTestStore(t)
	root := chatTestRoot(t, store, project)
	other := chatTestRoot(t, store, project)
	want := sessionwire.File{Path: "/kept/report.txt", Size: 42}
	_, err := store.Commit(t.Context(), sessionwire.Commit{
		SessionID: root.ID,
		Outputs: []sessionwire.Output{{
			Type:        sessionwire.OutputMessage,
			Content:     "📎 report.txt (42B) → /kept/report.txt",
			Key:         "tool:send:file:0",
			PersistOnly: true,
			MessageRef:  -1,
			Attributes:  map[string]any{sessionwire.OutputAttributeFile: want},
		}},
	})
	require.NoError(t, err)
	rows, err := store.ChatOutputs(t.Context(), root.ID, 0, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	rowID := rows[0].ID
	file, err := store.OutputFile(t.Context(), root.ID, rowID)
	require.NoError(t, err)
	assert.Equal(t, &want, file)
	without := chatTestOutput(t, store, root.ID, "plain")

	for _, tc := range []struct {
		session int64
		row     int64
	}{
		{session: other.ID, row: rowID},
		{session: root.ID, row: without},
		{session: root.ID, row: rowID + 100},
	} {
		file, err := store.OutputFile(t.Context(), tc.session, tc.row)
		require.NoError(t, err)
		assert.Nil(t, file)
	}
}
