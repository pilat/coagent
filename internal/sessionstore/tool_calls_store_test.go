package sessionstore

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
)

func TestCallMessages_IncludeCompactedAndLeaveOutRejected(t *testing.T) {
	ctx := t.Context()
	store, db, project := newTestStore(t)
	owner := sessionstoretest.BareRoot(t, db, project, "model", "", nil)
	foreign := sessionstoretest.BareRoot(t, db, project, "model", "", nil)
	const single = `[{"ID":"same","Name":"bash","Arguments":{"command":"one"}}]`
	const parallel = `[{"ID":"a","Name":"bash"},{"ID":"b","Name":"bash"}]`
	for _, row := range []struct {
		owner     int64
		calls     string
		compacted any
		rejected  any
		finish    any
	}{
		{owner: owner, calls: single},
		{owner: owner, calls: parallel, compacted: "2026-01-01 00:00:00"},
		{owner: owner, calls: single, rejected: "output_length", finish: "length"},
		{owner: owner, calls: `[{"ID":"unasked","Name":"bash"}]`},
		{owner: foreign, calls: single},
	} {
		_, err := db.ExecContext(ctx, `INSERT INTO messages
			(session_id, role, content, tool_calls, compacted_at, rejected_reason, finish_type)
			VALUES (?, 'assistant', '', ?, ?, ?, ?)`,
			row.owner, row.calls, row.compacted, row.rejected, row.finish)
		require.NoError(t, err)
	}

	messages, err := store.CallMessages(ctx, []int64{owner}, []string{"same", "a", "b"})
	require.NoError(t, err)
	require.Len(t, messages, 2, "one result per message, including the compacted one")
	assert.ElementsMatch(t, []CallMessage{
		{SessionID: owner, ToolCalls: json.RawMessage(single)},
		{SessionID: owner, ToolCalls: json.RawMessage(parallel)},
	}, messages)

	messages, err = store.CallMessages(ctx, []int64{owner, foreign}, []string{"same"})
	require.NoError(t, err)
	assert.ElementsMatch(t, []CallMessage{
		{SessionID: owner, ToolCalls: json.RawMessage(single)},
		{SessionID: foreign, ToolCalls: json.RawMessage(single)},
	}, messages)
}
