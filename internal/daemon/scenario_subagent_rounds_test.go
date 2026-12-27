package daemon

import (
	"database/sql"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

// subagentOf reads one subagent of rootID as ListSubagents serves it to an operator.
func (h *harness) subagentOf(rootID, childID int64) controllerapi.SubagentInfo {
	h.t.Helper()
	control, ok := newTestController(h.mgr).ForManager("alpha").(controllerapi.ChatFocusController)
	require.True(h.t, ok)
	infos, err := control.Subagents(h.ctx, rootID)
	require.NoError(h.t, err)
	for _, info := range infos {
		if info.SessionID == childID {
			return info
		}
	}
	require.FailNow(h.t, "subagent not listed", "root %d lists no subagent %d", rootID, childID)
	return controllerapi.SubagentInfo{}
}

// outputContaining is the id of rootID's first output row whose content contains text.
func (h *harness) outputContaining(rootID int64, text string) int64 {
	h.t.Helper()
	var id int64
	require.NoError(h.t, h.db.QueryRowContext(h.ctx, `SELECT MIN(id) FROM session_outbox
		WHERE session_id = ? AND instr(content, ?) > 0`, rootID, text).Scan(&id), text)
	require.NotZero(h.t, id, "root %d has no output row containing %q", rootID, text)
	return id
}

// requireRoundsAgree checks that the recorded rounds mirror the link: rounds 1..activation_seq, the last
// open exactly while the link is active, ended in the link's state (a kill keeps a recorded stop), and
// delivered exactly when the link is.
func (h *harness) requireRoundsAgree(childID int64) {
	h.t.Helper()
	link := h.link(childID)
	require.NotNil(h.t, link)
	rows, err := h.db.QueryContext(h.ctx, `SELECT seq, end_state, delivered_at IS NOT NULL
		FROM subagent_rounds WHERE child_id = ? ORDER BY seq`, childID)
	require.NoError(h.t, err)
	defer rows.Close()
	var seqs []int64
	var end sql.NullString
	var delivered bool
	for rows.Next() {
		var seq int64
		require.NoError(h.t, rows.Scan(&seq, &end, &delivered))
		seqs = append(seqs, seq)
	}
	require.NoError(h.t, rows.Err())
	want := make([]int64, link.ActivationSeq)
	for i := range want {
		want[i] = int64(i + 1)
	}
	require.Equal(h.t, want, seqs, "one round per activation of subagent %d", childID)
	active := link.State == sessionwire.SubagentStateSpawned || link.State == sessionwire.SubagentStateRunning
	require.Equal(h.t, !active, end.Valid, "current round open ⇔ link active (%s)", link.State)
	if end.Valid && end.String != string(link.State) {
		require.Equal(h.t, sessionwire.SubagentStateKilled, link.State, "only a kill may leave an earlier end")
		require.Equal(h.t, string(sessionwire.SubagentStateStopped), end.String)
	}
	require.Equal(h.t, link.DeliveredAt != 0, delivered, "round delivered ⇔ link delivered")
}

// A subagent spawning its own subagent: the nested round points at its caller's round instead of a root
// output row, and a follow-up the root sends to the grandchild anchors at the root's step while its result
// returns to the grandchild's parent.
func TestHarnessScenario_NestedSubagentRoundsAnchorToTheirCallers(t *testing.T) {
	var grandchildID atomic.Int64
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		switch {
		case hasUserContaining(messages, "GRANDCHILD_WORK"):
			if hasUserContaining(messages, "ROOT_FOLLOW_UP") {
				return textReply("grandchild follow-up answer")
			}
			return textReply("grandchild answer")
		case hasUserContaining(messages, "CHILD_WORK"):
			if hasUserContaining(messages, "<subagent_completion>") {
				return textReply("child saw the grandchild follow-up")
			}
			if hasToolResultFor(messages, tool.IDTask) {
				return textReply("child answer")
			}
			return callReply("inner-task", tool.IDTask,
				`{"prompt":"GRANDCHILD_WORK","description":"inner","subagent_type":"general"}`)
		case hasUserContaining(messages, "now follow up the grandchild"):
			if hasToolResultFor(messages, tool.IDSendToSubagent) {
				return textReply("root sent the follow-up")
			}
			return &llmwire.Response{ToolCalls: []llmwire.ToolCall{{
				ID: "root-send", Name: tool.IDSendToSubagent,
				Arguments: fmt.Appendf(nil, `{"id":%d,"message":"ROOT_FOLLOW_UP check again"}`, grandchildID.Load()),
			}}}
		case hasToolResultFor(messages, tool.IDTask):
			return textReply("root got the child")
		}
		return callReply(
			taskCallID,
			tool.IDTask,
			`{"prompt":"CHILD_WORK","description":"outer","subagent_type":"general"}`,
		)
	}
	h := newHarness(t, harnessOptions{respond: respond})
	rootID := h.ask("spawn a nested tree", "root got the child")
	child := h.linkByCall(rootID, taskCallID)
	require.NotNil(t, child)
	grandchild := h.linkByCall(child.ChildID, "inner-task")
	require.NotNil(t, grandchild)
	grandchildID.Store(grandchild.ChildID)

	nested := h.subagentOf(rootID, grandchild.ChildID)
	require.Len(t, nested.Rounds, 1)
	first := nested.Rounds[0]
	assert.Equal(t, controllerapi.RoundStartSpawn, first.Start)
	assert.Equal(t, child.ChildID, first.FromSessionID, "the child's task call handed the work over")
	assert.Zero(t, first.FromOutputID, "a subagent caller has no output rows")
	assert.EqualValues(t, 1, first.FromRound, "the call was made in the child's first round")
	assert.EqualValues(t, 1, first.ToRound, "the foreground result returned within that round")
	assert.Zero(t, first.ToOutputID)
	assert.Equal(t, controllerapi.RoundEndCompleted, first.End)

	h.say(rootID, "now follow up the grandchild")
	h.waitAnswer(rootID, "root sent the follow-up")
	h.waitUntil("grandchild result reached the child", func() bool {
		link := h.link(grandchild.ChildID)
		return link.ActivationSeq == 2 && link.DeliveredAt != 0 &&
			lastAssistantTextDTO(h.messages(child.ChildID)) == "child saw the grandchild follow-up" &&
			!h.mgr.HasActiveLoop(child.ChildID)
	})

	h.waitUntil("child's second round delivered to the root", func() bool {
		link := h.link(child.ChildID)
		return link.ActivationSeq == 2 && link.DeliveredAt != 0
	})
	h.waitAnswer(rootID, "root sent the follow-up")

	nested = h.subagentOf(rootID, grandchild.ChildID)
	require.Len(t, nested.Rounds, 2)
	second := nested.Rounds[1]
	assert.Equal(t, controllerapi.RoundStartFollowUp, second.Start)
	assert.True(t, second.Background)
	assert.Equal(t, rootID, second.FromSessionID, "any ancestor may send the follow-up")
	assert.Equal(t, h.outputContaining(rootID, "→ "+tool.IDSendToSubagent), second.FromOutputID)
	assert.EqualValues(t, 2, second.ToRound, "the result woke the child into its second round")
	assert.Zero(t, second.ToOutputID, "the result went to the child, not the root")

	outer := h.subagentOf(rootID, child.ChildID)
	require.Len(t, outer.Rounds, 2)
	assert.Equal(t, controllerapi.RoundStartWake, outer.Rounds[1].Start, "its subagent's result reopened the child")
	for _, id := range []int64{child.ChildID, grandchild.ChildID} {
		h.requireRoundsAgree(id)
	}
	for _, message := range h.messages(grandchild.ChildID) {
		if strings.Contains(message.Content, "ROOT_FOLLOW_UP") {
			assert.True(t, strings.HasSuffix(message.Content, "] ROOT_FOLLOW_UP check again"),
				"the follow-up's caller attributes never reach the model: %q", message.Content)
			assert.NotContains(t, message.Content, "coagent session")
		}
	}
}
