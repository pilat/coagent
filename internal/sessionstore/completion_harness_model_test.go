package sessionstore_test

import (
	"context"
	"fmt"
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

// The durable completion check survives process restart: a crash between the
// hidden candidate and its confirmation must resume the same pending check,
// not duplicate the nudge or accept an unrelated stop.
func TestHarnessModel_CompletionCheckRestartAndDelivery(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	sessionID := seedCompletionSession(t, store, db, projectID)

	candidate, err := store.Commit(
		ctx,
		sessionwire.Commit{
			SessionID:     sessionID,
			RootID:        sessionID,
			Messages:      []*transcript.Message{assistantStopMessage("first answer")},
			ObserveBudget: true,
			Unfired: sessionwire.Parts{
				Messages: []*transcript.Message{{Role: "user", Content: "second look"}},
				State: sessionwire.StatePatch{
					Iteration:       new(1),
					EmptyStopStreak: new(2),
					Candidate:       &sessionwire.CandidateChange{Expected: 0, NextRef: 0},
				},
			},
		},
	)
	require.NoError(t, err)
	require.Positive(t, candidate.MessageIDs[0])
	require.Positive(t, candidate.MessageIDs[1])

	// Restart: a fresh store over the same database carries no memory.
	restarted := testStore(db)

	state, err := restarted.LoadCompletionCheckState(ctx, sessionID)
	require.NoError(t, err)
	require.NotNil(t, state.CandidateID)
	assert.Equal(t, candidate.MessageIDs[0], *state.CandidateID,
		"restart must preserve the pending candidate identity")
	assert.Equal(t, 2, state.EmptyStopStreak,
		"restart must preserve the durable empty streak")

	confirmed, err := restarted.Commit(
		ctx,
		sessionwire.Commit{
			SessionID:     sessionID,
			RootID:        sessionID,
			Messages:      []*transcript.Message{assistantStopMessage("confirmed answer")},
			ObserveBudget: true,
			Unfired: sessionwire.Parts{
				Outputs: []sessionwire.Output{
					{
						Type:          sessionwire.OutputMessage,
						Content:       "confirmed answer",
						MessageRef:    0,
						Phase:         "final",
						ReleasesInput: true,
					},
				},
				State: sessionwire.StatePatch{
					Iteration:         new(2),
					EmptyStopStreak:   new(0),
					Candidate:         &sessionwire.CandidateChange{Expected: candidate.MessageIDs[0], NextRef: -1},
					ConfirmedAnswerID: new(candidate.MessageIDs[0]),
				},
			},
		},
	)
	require.NoError(t, err)
	require.NotNil(t, confirmed.Outputs)

	var outbox int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM session_outbox WHERE session_id = ?`, sessionID).Scan(&outbox))
	assert.Equal(t, 1, outbox, "confirmation publishes exactly one releasing output")

	var content string
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT content FROM session_outbox WHERE session_id = ?`, sessionID).
		Scan(&content))
	assert.NotContains(t, content, "first answer",
		"the hidden candidate text must never reach the manager")

	state, err = restarted.LoadCompletionCheckState(ctx, sessionID)
	require.NoError(t, err)
	assert.Nil(t, state.CandidateID, "confirmation clears the pending check")

	// Replaying the confirmed commit with the same candidate id is a stale
	// transition, not a second publication.
	_, err = restarted.Commit(
		ctx,
		sessionwire.Commit{
			SessionID:     sessionID,
			RootID:        sessionID,
			Messages:      []*transcript.Message{assistantStopMessage("replayed confirmation")},
			ObserveBudget: true,
			Unfired: sessionwire.Parts{
				Outputs: []sessionwire.Output{
					{
						Type:          sessionwire.OutputMessage,
						Content:       "replayed confirmation",
						MessageRef:    0,
						Phase:         "final",
						ReleasesInput: true,
					},
				},
				State: sessionwire.StatePatch{
					Iteration:         new(3),
					EmptyStopStreak:   new(0),
					Candidate:         &sessionwire.CandidateChange{Expected: candidate.MessageIDs[0], NextRef: -1},
					ConfirmedAnswerID: new(candidate.MessageIDs[0]),
				},
			},
		},
	)
	require.ErrorIs(t, err, sessionstore.ErrCompletionCheckConflict)

	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM session_outbox WHERE session_id = ?`, sessionID).Scan(&outbox))
	assert.Equal(t, 1, outbox, "a stale replay must not publish a second output")
}

func TestHarnessModel_CompletionNudgeGenerationSurvivesToolAndRestart(t *testing.T) {
	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	sessionID := seedCompletionSession(t, store, db, projectID)
	input, err := enqueueInput(ctx, store, sessionID, sessionwire.InputSourceUser, "first task")
	require.NoError(t, err)
	_, err = acceptInput(ctx, store, input.ID, "first task")
	require.NoError(t, err)
	_, err = store.Commit(ctx, sessionwire.Commit{
		SessionID: sessionID, Messages: []*transcript.Message{assistantStopMessage("candidate")},
		Unfired: sessionwire.Parts{
			Messages: []*transcript.Message{{Role: "user", Content: "second look"}},
			State: sessionwire.StatePatch{
				Candidate: &sessionwire.CandidateChange{NextRef: 0}, MarkCompletionNudge: true,
			},
		},
	})
	require.NoError(t, err)
	state, err := testStore(db).LoadCompletionCheckState(ctx, sessionID)
	require.NoError(t, err)
	assert.True(t, state.NudgedThisGeneration)
	require.NotNil(t, state.CandidateID)
	var nudgeGeneration, inputGeneration int64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT completion_nudge_generation, model_input_generation
		FROM sessions WHERE id = ?`, sessionID).Scan(&nudgeGeneration, &inputGeneration))
	assert.Equal(t, inputGeneration, nudgeGeneration)
	_, err = store.Commit(ctx, sessionwire.Commit{SessionID: sessionID, ToolResults: []*transcript.Message{{
		Role: "tool", ToolCallID: "c1", ToolName: "read", Content: "ran",
	}}})
	require.NoError(t, err)
	state, err = testStore(db).LoadCompletionCheckState(ctx, sessionID)
	require.NoError(t, err)
	assert.Nil(t, state.CandidateID)
	assert.True(t, state.NudgedThisGeneration)
	input, err = enqueueInput(ctx, store, sessionID, sessionwire.InputSourceUser, "follow-up")
	require.NoError(t, err)
	_, err = acceptInput(ctx, store, input.ID, "follow-up")
	require.NoError(t, err)
	state, err = testStore(db).LoadCompletionCheckState(ctx, sessionID)
	require.NoError(t, err)
	assert.False(t, state.NudgedThisGeneration)
}

// The empty-stop ladder is durable per attempt: restarts between attempts
// continue the same count, and the terminal notice commits exactly once.
func TestHarnessModel_CompletionEmptyStopEscalation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store, db, projectID := newTestStore(t)
	sessionID := seedCompletionSession(t, store, db, projectID)

	for attempt := 1; attempt <= 5; attempt++ {
		result, err := store.Commit(
			ctx,
			sessionwire.Commit{
				SessionID:     sessionID,
				RootID:        sessionID,
				Messages:      []*transcript.Message{{Role: "assistant", Content: "  ", FinishType: "stop"}},
				ObserveBudget: true,
				Unfired: sessionwire.Parts{
					Messages: []*transcript.Message{{Role: "user", Content: "continue"}},
					State: sessionwire.StatePatch{
						Iteration:       new(attempt),
						EmptyStopStreak: new(attempt),
					},
				},
			},
		)
		require.NoError(t, err)
		state, stateErr := store.LoadCompletionCheckState(ctx, sessionID)
		require.NoError(t, stateErr)
		assert.Equal(t, attempt, state.EmptyStopStreak)
		assert.Empty(t, result.Outputs, "attempt %d stays hidden", attempt)

		// Restart at each boundary: the streak must continue, never reset.
		store = testStore(db)
	}

	var outbox int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM session_outbox WHERE session_id = ?`, sessionID).Scan(&outbox))
	assert.Zero(t, outbox, "warn-level empty stops publish nothing")

	state, err := store.LoadCompletionCheckState(ctx, sessionID)
	require.NoError(t, err)
	assert.Equal(t, 5, state.EmptyStopStreak)

	terminal, err := store.Commit(
		ctx,
		sessionwire.Commit{
			SessionID:     sessionID,
			RootID:        sessionID,
			Messages:      []*transcript.Message{{Role: "assistant", Content: "", FinishType: "stop"}},
			ObserveBudget: true,
			Unfired: sessionwire.Parts{
				Outputs: []sessionwire.Output{
					{
						Type:          sessionwire.OutputMessage,
						Content:       sessionwire.EmptyStopTerminalNotice(sessionstore.EmptyStopTerminalStreak),
						MessageRef:    0,
						Phase:         "final",
						ReleasesInput: true,
					},
				},
				State: sessionwire.StatePatch{
					Iteration:       new(6),
					EmptyStopStreak: new(sessionstore.EmptyStopTerminalStreak),
				},
			},
		},
	)
	require.NoError(t, err)
	require.NotNil(t, terminal.Outputs)

	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM session_outbox WHERE session_id = ?`, sessionID).Scan(&outbox))
	assert.Equal(t, 1, outbox, "the sixth empty stop commits one terminal notice")

	var sourceKey string
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COALESCE(source_key, '') FROM session_outbox WHERE session_id = ?`,
		sessionID).Scan(&sourceKey))
	assert.Equal(t, fmt.Sprintf("message:%d:final", terminal.MessageIDs[0]), sourceKey,
		"the terminal notice is keyed to its attempt for idempotent replay")

	replay, err := store.EnqueueOutput(ctx, sessionstore.OutputDraft{
		SessionID: sessionID, Type: sessionwire.OutputMessage,
		Content:   sessionwire.EmptyStopTerminalNotice(sessionstore.EmptyStopTerminalStreak),
		SourceKey: sourceKey, ReleasesInput: true,
	})
	require.NoError(t, err)
	assert.True(t, replay.Existing, "same-key redelivery must reuse the row")

	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM session_outbox WHERE session_id = ?`, sessionID).Scan(&outbox))
	assert.Equal(t, 1, outbox, "the terminal notice commits exactly once")
}

// The wake-source projection reads the producer ledger first: a completed but
// undelivered non-blocking child owns the next turn, while a delivered link or
// a stopped/killed one owns nothing.
func TestHarnessModel_CompletionWakeRaceClosed(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store, db, projectID := newTestStore(t)

	parent := sessionstoretest.BareRoot(t, sDB(store), projectID, "m", "", nil)
	childID, err := createChild(ctx, store, projectID, parent, parent, "general", "m", "")
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `INSERT INTO subagent_links
		(parent_id, child_id, task_call_id, blocking, depth, state, outcome, created_at)
		VALUES (?, ?, ?, 0, 0, 'completed', 'completed', ?)`,
		parent, childID, "task-1", time.Now().UTC().Unix())
	require.NoError(t, err)
	sessionstoretest.LinkRound(t, db, childID, "completed", "completed")

	has, err := store.HasBackgroundWakeSource(ctx, parent)
	require.NoError(t, err)
	assert.True(t, has,
		"a completed undelivered child promises automatic delivery: ledger first, inbox later")

	_, err = db.ExecContext(ctx, `UPDATE subagent_links
		SET delivered_at = ? WHERE child_id = ?`, time.Now().UTC().Unix(), childID)
	require.NoError(t, err)

	has, err = store.HasBackgroundWakeSource(ctx, parent)
	require.NoError(t, err)
	assert.False(t, has, "a delivered link no longer owns the next turn")

	for _, state := range []string{"stopped", "killed"} {
		other := sessionstoretest.BareRoot(t, sDB(store), projectID, "m", "", nil)
		otherChild, err := createChild(ctx, store, projectID, other, other, "general", "m", "")
		require.NoError(t, err)

		_, err = db.ExecContext(ctx, `INSERT INTO subagent_links
			(parent_id, child_id, task_call_id, blocking, depth, state, created_at)
			VALUES (?, ?, ?, 0, 0, ?, ?)`,
			other, otherChild, "task-1", state, time.Now().UTC().Unix())
		require.NoError(t, err)
		sessionstoretest.LinkRound(t, db, otherChild, state, "")

		has, err := store.HasBackgroundWakeSource(ctx, other)
		require.NoError(t, err)
		assert.False(t, has, "state %s promises no wake and must not bypass the check", state)
	}
}

// The background delivery leg keeps the wake until the inbox is promoted: the
// undelivered completed link, then the pending inbox row, owns the next turn,
// and promotion clears the stale check in the same commit.
func TestHarnessModel_CompletionDeliveryThenPromotionInvalidates(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store, db, projectID := newTestStore(t)

	parent := sessionstoretest.BareRoot(t, sDB(store), projectID, "m", "", nil)
	childID, err := createChild(ctx, store, projectID, parent, parent, "general", "m", "")
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `INSERT INTO subagent_links
		(parent_id, child_id, task_call_id, blocking, depth, state, outcome, created_at)
		VALUES (?, ?, ?, 0, 0, 'completed', 'completed', ?)`,
		parent, childID, "task-1", time.Now().UTC().Unix())
	require.NoError(t, err)
	sessionstoretest.LinkRound(t, db, childID, "completed", "completed")

	seedPendingCheck(t, db, parent)

	link, err := subagent.NewStore(db, testStore(db)).GetLink(ctx, childID)
	require.NoError(t, err)

	won, err := newTestSubagentStore(db).DeliverBackgroundCompletion(ctx, *link, 1)
	require.NoError(t, err)
	require.True(t, won)

	has, err := store.HasBackgroundWakeSource(ctx, parent)
	require.NoError(t, err)
	assert.True(t, has, "the pending inbox row owns the next turn after ledger delivery")

	input, err := store.PeekPending(ctx, parent)
	require.NoError(t, err)

	_, err = acceptInput(ctx, store, input.ID, input.RawContent)
	require.NoError(t, err)

	candidate, streak := readCompletionState(t, db, parent)
	assert.False(t, candidate.Valid, "promotion clears the stale candidate")
	assert.Zero(t, streak, "promotion resets the empty streak")
}
