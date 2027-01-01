package sessionstore

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

// An outcome signal row names its target from the inbox row its key points at, in every read of the log; a row
// keyed by the same input for another purpose, and every other row, names none.
func TestChatOutputs_SignalRowsNameTheirTarget(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _, project := newTestStore(t)
	watcher := chatTestRoot(t, store, project)
	target := chatTestRoot(t, store, project)
	input, err := enqueueFact(
		ctx,
		store,
		watcher.ID,
		sessionwire.InputSourceSubagent,
		"host line",
		map[string]any{
			sessionwire.InputAttributeSignalTargetID: target.ID,
			sessionwire.InputAttributeSignalNotice:   "🔔 notice",
			sessionwire.InputAttributeSignalRunID:    42,
		},
	)
	require.NoError(t, err)
	row := func(content, suffix string) sessionwire.Output {
		return sessionwire.Output{
			Type: sessionwire.OutputMessage, Content: content, PersistOnly: true, MessageRef: -1,
			Key: fmt.Sprintf("input:%d:%s", input.ID, suffix),
		}
	}
	_, err = store.Commit(ctx, sessionwire.Commit{
		SessionID: watcher.ID,
		Accept: []sessionwire.Accept{
			{
				InputID:    input.ID,
				State:      sessionwire.InputStateAccepted,
				Content:    "host line",
				LinkRef:    -1,
				ModelBound: true,
			},
		},
		Outputs: []sessionwire.Output{row("↪ sent", "sent"), row("🔔 notice", "signal")},
	})
	require.NoError(t, err)
	chatTestOutput(t, store, watcher.ID, "answer")

	targets := func(rows []ChatOutput) map[string][2]int64 {
		got := make(map[string][2]int64)
		for _, row := range rows {
			got[row.Content] = [2]int64{row.SignalTargetID, row.SignalRunID}
		}
		return got
	}
	want := map[string][2]int64{"🔔 notice": {target.ID, 42}, "↪ sent": {}, "answer": {}}
	after, err := store.ChatOutputs(ctx, watcher.ID, 0, 10)
	require.NoError(t, err)
	assert.Equal(t, want, targets(after), "ChatOutputs")
	before, _, err := store.ChatOutputsBefore(ctx, watcher.ID, 0, 10)
	require.NoError(t, err)
	assert.Equal(t, want, targets(before), "ChatOutputsBefore")
	entry, _, err := store.ChatEntry(ctx, watcher.ID, 10)
	require.NoError(t, err)
	assert.Equal(t, want, targets(entry), "ChatEntry")
}

func TestChatOutputs_DisplayNameSurvivesKill(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _, project := newTestStore(t)
	root := chatTestRoot(t, store, project)
	chatTestOutput(t, store, root.ID, "answer")
	for _, title := range []string{"", "chosen title"} {
		if title != "" {
			require.NoError(t, store.SetSessionTitle(ctx, root.ID, title))
		}
		rows, err := store.ChatOutputs(ctx, root.ID, 0, 10)
		require.NoError(t, err)
		require.Len(t, rows, 1)
		want := "test"
		if title != "" {
			want += " · " + title
		}
		assert.Equal(t, want, rows[0].Name)
	}
	_, err := store.MarkSessionKilledWithOutput(ctx, root.ID, 0)
	require.NoError(t, err)
	rows, err := store.ChatOutputs(ctx, root.ID, 0, 10)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	for _, row := range rows {
		assert.Equal(t, "test · chosen title", row.Name)
	}
}
