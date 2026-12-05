package sessionstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/transcript"
)

// The tree's from_round/to_round and the conversation read's per-message round share one rule.
func TestRoundOf_UnknownOpeningIsUnknownOnlyUntilTheNextKnownOne(t *testing.T) {
	gapped := []roundOpening{{seq: 1, message: 10}, {seq: 2, message: 0}, {seq: 3, message: 50}}
	unknownFirst := []roundOpening{{seq: 1, message: 0}, {seq: 2, message: 30}}
	for _, tt := range []struct {
		name     string
		openings []roundOpening
		message  int64
		want     int64
	}{
		{name: "before the first known opening is round 1", openings: gapped, message: 5, want: 1},
		{name: "a known opening's own message stays in its round", openings: gapped, message: 10, want: 1},
		{name: "same before an unknown trailing opening", openings: gapped[:2], message: 10, want: 1},
		{name: "after an unknown opening", openings: gapped, message: 20, want: 0},
		{name: "at the next known opening", openings: gapped, message: 50, want: 3},
		{name: "after the next known opening", openings: gapped, message: 90, want: 3},
		{name: "unknown first opening still holds round 1", openings: unknownFirst, message: 20, want: 1},
		{name: "known second opening", openings: unknownFirst, message: 30, want: 2},
		{name: "unknown trailing opening", openings: gapped[:2], message: 40, want: 0},
		{name: "no rounds", message: 40, want: 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, roundOf(tt.openings, tt.message))
		})
	}
}

func TestRoundAnchors_ForegroundEndsAtItsCallStepAndBackgroundAtTheNextRow(t *testing.T) {
	const root, child, grandchild = 1, 2, 3
	outputs := []messageOutput{{id: 501, message: 100}, {id: 502, message: 140}, {id: 503, message: 120}}
	anchors := roundAnchors{rootID: root, outputs: outputs, rounds: map[int64][]roundRow{
		child: {
			{Seq: 1, Blocking: true, FromSessionID: root, EndState: "completed", fromMessage: 100, openingMessage: 101},
			{Seq: 2, Blocking: true, FromSessionID: root, EndState: "error", fromMessage: 100, openingMessage: 0},
			{
				Seq:            3,
				FromSessionID:  root,
				EndState:       "completed",
				fromMessage:    120,
				openingMessage: 125,
				resultMessage:  130,
			},
			{Seq: 4, FromSessionID: root, fromMessage: 140, openingMessage: 145},
		},
		grandchild: {
			{
				Seq:            1,
				Blocking:       true,
				FromSessionID:  child,
				EndState:       "completed",
				fromMessage:    126,
				openingMessage: 127,
			},
			{
				Seq:            2,
				FromSessionID:  root,
				EndState:       "completed",
				fromMessage:    140,
				openingMessage: 141,
				resultMessage:  146,
			},
		},
	}}

	rounds := anchors.resolve(child, root)
	require.Len(t, rounds, 4)
	assert.Equal(t, [2]int64{501, 501}, [2]int64{rounds[0].FromOutputID, rounds[0].ToOutputID},
		"a delivered foreground round leaves and rejoins at its call step")
	assert.Equal(t, int64(501), rounds[1].ToOutputID, "an undelivered ended foreground round still rejoins there")
	assert.Equal(t, [2]int64{503, 502}, [2]int64{rounds[2].FromOutputID, rounds[2].ToOutputID},
		"a background round rejoins at the first row published after its result was accepted")
	assert.Equal(t, int64(502), rounds[3].FromOutputID)
	assert.Zero(t, rounds[3].ToOutputID, "an open round has not rejoined")

	nested := anchors.resolve(grandchild, child)
	require.Len(t, nested, 2)
	assert.Zero(t, nested[0].FromOutputID)
	assert.Equal(t, [2]int64{3, 3}, [2]int64{nested[0].FromRound, nested[0].ToRound},
		"a subagent caller's call and its foreground result sit in its round 3")
	assert.Equal(t, int64(502), nested[1].FromOutputID)
	assert.Equal(t, int64(4), nested[1].ToRound, "a background result lands in the parent round holding it")
}

// The conversation read numbers each message by the same rule as the tree's anchors.
func TestSubagentMessages_RoundsFollowTheRecordedOpenings(t *testing.T) {
	store, db, projectID := newTestStore(t)
	ctx := t.Context()
	root := sessionstoretest.BareRoot(t, db, projectID, "m", "", nil)
	child, err := store.CreateSubagentSession(ctx, projectID, root, root, "general", "m", "")
	require.NoError(t, err)

	message := func(text string) int64 {
		t.Helper()
		id, err := appendMessage(ctx, store, child, &transcript.Message{Role: llmwire.RoleUser, Content: text})
		require.NoError(t, err)
		return id
	}
	opening := func(accepted int64) int64 {
		t.Helper()
		result, err := db.ExecContext(ctx, `INSERT INTO session_inbox (session_id, source, raw_content, received_at,
			state, resolved_at, accepted_message_id) VALUES (?, 'agent', 'x', CURRENT_TIMESTAMP, 'accepted',
			CURRENT_TIMESTAMP, ?)`, child, accepted)
		require.NoError(t, err)
		id, err := result.LastInsertId()
		require.NoError(t, err)
		return id
	}
	early := message("before any recorded opening")
	first := message("round one")
	middle := message("after an unrecorded opening")
	third := message("round three")
	_, err = db.ExecContext(ctx, `INSERT INTO subagent_rounds
		(child_id, seq, blocking, backfilled, start_kind, start_input_id, end_state) VALUES
		(?, 1, 0, 1, 'spawn', ?, 'unrecorded'), (?, 2, 0, 1, 'unrecorded', NULL, 'unrecorded'),
		(?, 3, 0, 1, 'follow_up', ?, NULL)`, child, opening(first), child, child, opening(third))
	require.NoError(t, err)

	messages, more, err := store.SubagentMessages(ctx, child, 0, 10)
	require.NoError(t, err)
	assert.False(t, more)
	rounds := map[int64]int64{}
	for _, msg := range messages {
		rounds[msg.ID] = msg.Round
	}
	assert.Equal(t, map[int64]int64{early: 1, first: 1, middle: 0, third: 3}, rounds)

	page, more, err := store.SubagentMessages(ctx, child, third, 2)
	require.NoError(t, err)
	assert.True(t, more, "an older message remains below the page")
	require.Len(t, page, 2)
	assert.Equal(t, []int64{first, middle}, []int64{page[0].ID, page[1].ID}, "oldest first")
}
