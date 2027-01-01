package pipelinestore

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (f *fixture) openChat() int64 {
	f.t.Helper()
	id, err := f.sessions.OpenProjectChat(f.t.Context(), sessionstore.RootCreate{
		ProjectID: f.project, Name: "p", WorkDir: f.workDir, Model: "m",
	})
	require.NoError(f.t, err)
	return id
}

func (f *fixture) startBy(pipelineID int64, startedBy string) int64 {
	f.t.Helper()
	progress, err := f.store.StartRun(f.t.Context(), Launch{PipelineID: pipelineID, StartedBy: startedBy})
	require.NoError(f.t, err)
	return progress.RunID
}

// endAll ends what runs in the order it began and returns the run's state after that.
func (f *fixture) endAll(runID int64, state controllerapi.BlockState) controllerapi.RunState {
	f.t.Helper()
	for {
		running, err := f.store.RunningExecutions(f.t.Context())
		require.NoError(f.t, err)
		if len(running) == 0 {
			details, err := f.store.Run(f.t.Context(), runID)
			require.NoError(f.t, err)
			return details.Run.State
		}
		_, err = f.store.EndBlock(f.t.Context(), running[0].ID, pipeline.Output{State: state})
		require.NoError(f.t, err)
	}
}

func (f *fixture) pendingLines(sessionID int64) []string {
	f.t.Helper()
	pending, err := f.sessions.ListPending(f.t.Context(), sessionID)
	require.NoError(f.t, err)
	var lines []string
	for _, input := range pending {
		lines = append(lines, input.RawContent)
	}
	return lines
}

func TestChatSignal_TellsEachEndOfARunOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	chat := f.openChat()
	saved := f.save(pipelinetest.Connected("AB", ">A", "A>B"))
	said := func(id int64, end string) string {
		return fmt.Sprintf("[Signal from coagent: run #%d of pipeline \"Test\", which you started, %s. "+
			"Read it with read_run (run_id %d).]", id, end, id)
	}

	for _, starter := range []string{controllerapi.StartedByOperator, controllerapi.StartedBySchedule, "app:x"} {
		assert.Equal(t, controllerapi.RunSucceeded, f.endAll(f.startBy(saved.ID, starter), controllerapi.BlockDone))
	}
	assert.Empty(t, f.pendingLines(chat), "a run that somebody else started tells the chat nothing")

	id := f.startBy(saved.ID, controllerapi.StartedByChat)
	assert.Empty(t, f.pendingLines(chat))
	require.Equal(t, controllerapi.RunSucceeded, f.endAll(id, controllerapi.BlockDone))
	want := []string{said(id, "succeeded")}
	assert.Equal(t, want, f.pendingLines(chat))

	_, err := f.store.RunAgain(t.Context(), id, "B")
	require.NoError(t, err)
	require.Equal(t, controllerapi.RunFailed, f.endAll(id, controllerapi.BlockFailed))
	want = append(want, said(id, "failed"))
	assert.Equal(t, want, f.pendingLines(chat), "running a block again brings a new end")

	stopped := f.startBy(saved.ID, controllerapi.StartedByChat)
	for range 2 {
		_, err := f.store.StopRun(t.Context(), stopped)
		require.NoError(t, err)
	}
	assert.Equal(t, append(want, said(stopped, "was stopped")), f.pendingLines(chat), "a repeated stop is one end")
}

func TestChatSignal_GoesToTheChatThatLivesNow(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	chat := f.openChat()
	saved := f.save(pipelinetest.Connected("A", ">A"))
	id := f.startBy(saved.ID, controllerapi.StartedByChat)
	cleared, _, err := f.sessions.ReplaceRoot(t.Context(), chat, "p", f.workDir)
	require.NoError(t, err)
	var started bool
	require.NoError(t, f.db.QueryRowContext(t.Context(),
		"SELECT episode_started_at IS NOT NULL FROM sessions WHERE id = ?", cleared.ID).Scan(&started))
	require.False(t, started)
	f.endAll(id, controllerapi.BlockDone)
	assert.Empty(t, f.pendingLines(chat))
	assert.Len(t, f.pendingLines(cleared.ID), 1)
	require.NoError(t, f.db.QueryRowContext(t.Context(),
		"SELECT episode_started_at IS NOT NULL FROM sessions WHERE id = ?", cleared.ID).Scan(&started))
	assert.True(t, started, "the notice starts the replacement chat's first episode")

	id = f.startBy(saved.ID, controllerapi.StartedByChat)
	_, err = f.db.ExecContext(t.Context(), "UPDATE sessions SET status = ? WHERE id = ?",
		sessionwire.SessionStatusStopped, cleared.ID)
	require.NoError(t, err)
	f.endAll(id, controllerapi.BlockDone)
	row, err := f.sessions.GetSession(t.Context(), cleared.ID)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.SessionStatusStopped, row.Status)
	assert.Len(t, f.pendingLines(cleared.ID), 2)

	id = f.startBy(saved.ID, controllerapi.StartedByChat)
	_, err = f.sessions.MarkSessionKilledWithOutput(t.Context(), cleared.ID, 0)
	require.NoError(t, err)
	assert.Equal(t, controllerapi.RunSucceeded, f.endAll(id, controllerapi.BlockDone), "a killed chat holds no run up")
}

func TestChatSignal_PreservesAnEarlierEpisode(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	chat := f.openChat()
	saved := f.save(pipelinetest.Connected("A", ">A"))
	const began = "2026-12-29 01:02:03+00:00"
	for _, status := range []sessionwire.SessionStatus{sessionwire.SessionStatusCompleted, sessionwire.SessionStatusError} {
		id := f.startBy(saved.ID, controllerapi.StartedByChat)
		_, err := f.db.ExecContext(t.Context(), "UPDATE sessions SET status = ?, episode_started_at = ? WHERE id = ?",
			status, began, chat)
		require.NoError(t, err)
		require.Equal(t, controllerapi.RunSucceeded, f.endAll(id, controllerapi.BlockDone))
		var actual string
		require.NoError(t, f.db.QueryRowContext(t.Context(),
			"SELECT CAST(episode_started_at AS TEXT) FROM sessions WHERE id = ?", chat).Scan(&actual))
		assert.Equal(t, began, actual, status)
	}
	assert.Len(t, f.pendingLines(chat), 2)
}

func TestChatSignal_ARefusedSignalDoesNotHoldTheRunOpen(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	chat := f.openChat()
	saved := f.save(pipelinetest.Connected("A", ">A"))
	id := f.startBy(saved.ID, controllerapi.StartedByChat)
	_, err := f.db.ExecContext(t.Context(), `CREATE TRIGGER refuse_signal BEFORE INSERT ON session_inbox
		WHEN new.source = 'subagent' BEGIN SELECT RAISE(ABORT, 'signal refused'); END`)
	require.NoError(t, err)
	assert.Equal(t, controllerapi.RunSucceeded, f.endAll(id, controllerapi.BlockDone))
	assert.Empty(t, f.pendingLines(chat))
}
