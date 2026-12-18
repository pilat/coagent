package backgroundprocess

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestStore_FinalizeIntentPrecedence(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)

	record := runningRecord(t, store, 2)

	won, err := store.RecordIntent(ctx, record.ID, sessionwire.ProcessIntentDeadline)
	require.NoError(t, err)
	require.True(t, won)

	// Natural completion arrives after the deadline intent: intent wins.
	finalized, won, err := store.Finalize(
		ctx,
		record.ID,
		sessionwire.ProcessEnd{State: sessionwire.ProcessStateCompleted, ExitCode: nil, OutputSize: 12},
	)
	require.NoError(t, err)
	require.True(t, won)
	assert.Equal(t, sessionwire.ProcessStateTimedOut, finalized.State)
	assert.Nil(t, finalized.ExitCode)
	assert.NotNil(t, finalized.FinishedAt)
	assert.Equal(t, int64(12), finalized.OutputSize)

	// A second finalize loses and re-reads the winner.
	loser, won, err := store.Finalize(
		ctx,
		record.ID,
		sessionwire.ProcessEnd{State: sessionwire.ProcessStateCompleted, ExitCode: nil, OutputSize: 99},
	)
	require.NoError(t, err)
	assert.False(t, won)
	assert.Equal(t, sessionwire.ProcessStateTimedOut, loser.State)
}

func TestStore_FinalizeNaturalExitWithoutIntent(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)

	record := runningRecord(t, store, 2)
	code := 7

	finalized, won, err := store.Finalize(
		ctx,
		record.ID,
		sessionwire.ProcessEnd{State: sessionwire.ProcessStateFailed, ExitCode: &code, OutputSize: 42},
	)
	require.NoError(t, err)
	require.True(t, won)
	assert.Equal(t, sessionwire.ProcessStateFailed, finalized.State)
	require.NotNil(t, finalized.ExitCode)
	assert.Equal(t, 7, *finalized.ExitCode)
}

func TestStore_FinalizeInsertsProcessInboxInput(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	provider, err := migrate.NewProvider(db)
	require.NoError(t, err)
	_, err = provider.Up(ctx)
	require.NoError(t, err)
	require.NoError(t, seedProcessTestSessions(ctx, db))
	store := NewStore(db, sessionstore.NewStore(db))
	record := runningRecord(t, store, 2)
	zero := 0
	_, won, err := store.Finalize(
		ctx,
		record.ID,
		sessionwire.ProcessEnd{State: sessionwire.ProcessStateCompleted, ExitCode: &zero, OutputSize: 0},
	)
	require.NoError(t, err)
	require.True(t, won)

	var (
		source         string
		inputSessionID int64
		content        string
	)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT session_id, source, raw_content
		FROM session_inbox WHERE json_extract(attributes, '$.process_id') = ?`, record.ID).
		Scan(&inputSessionID, &source, &content))
	assert.Equal(t, record.SessionID, inputSessionID)
	assert.Equal(t, "process", source)
	assert.Contains(t, content, "<process_completion>")
	assert.Contains(t, content, "process_id: "+record.ID)
}

func TestStore_FinalizeRetainsFactsBySessionStatus(t *testing.T) {
	tests := []struct {
		status string
		killed bool
		want   int
	}{
		{status: "active", want: 1},
		{status: "suspended", want: 1},
		{status: "completed", want: 1},
		{status: "stopped", want: 1},
		{status: "error", want: 1},
		{status: "stopping", want: 1},
		{status: "terminating"},
		{status: "killed", killed: true},
	}

	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			ctx := context.Background()
			db := newTestDB(t)

			provider, err := migrate.NewProvider(db)
			require.NoError(t, err)
			_, err = provider.Up(ctx)
			require.NoError(t, err)
			require.NoError(t, seedProcessTestSessions(ctx, db))
			var killedAt any
			if tt.killed {
				killedAt = time.Now().UTC()
			}
			_, err = db.ExecContext(ctx, `UPDATE sessions SET status = ?, killed_at = ? WHERE id = 2`,
				tt.status, killedAt)
			require.NoError(t, err)

			ledger := NewStore(db, sessionstore.NewStore(db))
			record := runningRecord(t, ledger, 2)
			zero := 0
			_, won, err := ledger.Finalize(
				ctx,
				record.ID,
				sessionwire.ProcessEnd{State: sessionwire.ProcessStateCompleted, ExitCode: &zero, OutputSize: 0},
			)
			require.NoError(t, err)
			require.True(t, won)

			var count int
			require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM session_inbox
				WHERE source = 'process' AND json_extract(attributes, '$.process_id') = ?`, record.ID).
				Scan(&count))
			assert.Equal(t, tt.want, count)
		})
	}
}

func TestFormatCompletionEscapesDynamicValues(t *testing.T) {
	created := time.Date(2026, 9, 9, 0, 0, 0, 0, time.UTC)
	finished := created.Add(1500 * time.Millisecond)
	output := filepath.Join(t.TempDir(), "result.output")
	require.NoError(t, os.WriteFile(output, []byte("<done>&\n"), 0o600))
	code := 0

	content := formatCompletion(sessionwire.Process{
		ID: "bgp_<one>", SessionID: 7, State: sessionwire.ProcessStateCompleted, ExitCode: &code,
		OutputPath: output, CreatedAt: created, FinishedAt: &finished,
	}, sessionwire.OutputPreview{Status: sessionwire.PreviewText, Text: "<done>&"})
	assert.Equal(t, strings.Join([]string{
		"<process_completion>",
		"process_id: bgp_&lt;one&gt;",
		"state: completed",
		"exit_code: 0",
		"duration: 1.5s",
		"origin_session_id: 7",
		"output_file: " + output,
		"preview_status: text",
		"final_output_preview:",
		"&lt;done&gt;&amp;",
		"</process_completion>",
	}, "\n"), content)
}

func TestStore_ListQueries(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)

	root := runningRecord(t, store, 1)
	other := runningRecord(t, store, 2)
	other.RootSessionID = 1
	require.NoError(t, store.UpdateOutputSize(ctx, other.ID, 42))

	byRoot, err := store.ListRunningByRoot(ctx, 1)
	require.NoError(t, err)
	assert.Len(t, byRoot, 2)

	byRoot2, err := store.ListRunningByRoot(ctx, 1)
	require.NoError(t, err)
	var matched *sessionwire.Process

	for i := range byRoot2 {
		if byRoot2[i].ID == other.ID {
			matched = &byRoot2[i]
		}
	}

	require.NotNil(t, matched)
	assert.Equal(t, int64(42), matched.OutputSize)

	zero := 0
	_, won, err := store.Finalize(
		ctx,
		root.ID,
		sessionwire.ProcessEnd{State: sessionwire.ProcessStateCompleted, ExitCode: &zero, OutputSize: 0},
	)
	require.NoError(t, err)
	require.True(t, won)

	byRoot, err = store.ListRunningByRoot(ctx, 1)
	require.NoError(t, err)
	assert.Len(t, byRoot, 1)
}

func TestService_InterruptNonterminalSweepsAdvertised(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	service := NewService(store)

	record := runningRecord(t, store, 2)
	processes := []sessionwire.Process{record}
	previews := map[string]sessionwire.OutputPreview{record.ID: {Status: sessionwire.PreviewEmpty}}

	count, err := service.InterruptNonterminal(ctx, processes, previews)
	require.NoError(t, err)
	assert.Equal(t, 1, count)

	final := waitState(t, store, record.ID, sessionwire.ProcessStateInterrupted, 5*time.Second)
	assert.Nil(t, final.ExitCode, "an interrupted sweep never signals a stored PID")
}

func TestService_RepeatedInterruptIsIdempotent(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	service := NewService(store)

	record := runningRecord(t, store, 2)
	processes := []sessionwire.Process{record}
	previews := map[string]sessionwire.OutputPreview{record.ID: {Status: sessionwire.PreviewEmpty}}

	first, err := service.InterruptNonterminal(ctx, processes, previews)
	require.NoError(t, err)
	require.Equal(t, 1, first)

	second, err := service.InterruptNonterminal(ctx, processes, previews)
	require.NoError(t, err)
	assert.Equal(t, 0, second, "an interrupted record must not re-interrupt")

	final, err := store.GetProcess(ctx, record.ID)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.ProcessStateInterrupted, final.State)
	assert.NotNil(t, final.FinishedAt)
}
