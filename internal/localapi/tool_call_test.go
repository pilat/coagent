package localapi

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/transcript"
)

func TestWebReads_ToolCallTakesASubagent(t *testing.T) {
	f := newAPIFixture(t)
	inside, outside := f.webTree(t), f.webTree(t)
	sessions := coagentv1connect.NewSessionServiceClient(f.appClient(t, "beta", inside.dir))
	read := func(id int64) error {
		_, err := sessions.GetToolCall(t.Context(), &coagentv1.GetToolCallRequest{
			SessionId:  id,
			ToolCallId: "call-1",
			MaxBytes:   1024,
		})

		return err
	}

	require.NoError(t, read(inside.child))
	unknown := refusalMessage(t, read(unknownID))
	foreign := refusalMessage(t, read(outside.child))
	assert.Equal(t, strings.ReplaceAll(unknown, strconv.Itoa(unknownID), strconv.FormatInt(outside.child, 10)), foreign)
	listed, err := sessions.ListSubagents(t.Context(), &coagentv1.ListSubagentsRequest{SessionId: inside.root})
	require.NoError(t, err)
	require.Len(t, listed.GetSubagents(), 1)
	assert.Equal(t, "task-1", listed.GetSubagents()[0].GetTaskCallId())
}

func TestWebReads_ToolCallBounds(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	id := inProcessRoot(t, f, "alpha")
	sessions := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))

	for _, req := range []*coagentv1.GetToolCallRequest{
		{SessionId: id, ToolCallId: "call-1", MaxBytes: 0},
		{SessionId: id, ToolCallId: "call-1", MaxBytes: 1048577},
		{SessionId: id, MaxBytes: 1024},
	} {
		_, err := sessions.GetToolCall(t.Context(), req)
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), "%v", req)
	}

	f.backend.mu.Lock()
	defer f.backend.mu.Unlock()

	assert.Empty(t, f.backend.callReads, "invalid reads do not reach the backend")
}

func TestWebReads_ToolCallFields(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	id := inProcessRoot(t, f, "alpha")
	f.backend.call = controllerapi.ToolCallDetail{
		Call: controllerapi.ToolCallInfo{
			ID:       "call:/1",
			Name:     "Bash",
			Argument: "exit 2",
			State:    controllerapi.ToolCallFailed,
		},
		Arguments: controllerapi.ClippedText{Text: `{"command":"exit 2"}`, OmittedBytes: 7},
		Result:    controllerapi.ClippedText{Text: "exit status 2", OmittedBytes: 11},
	}
	sessions := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))
	response, err := sessions.GetToolCall(t.Context(), &coagentv1.GetToolCallRequest{
		SessionId:  id,
		ToolCallId: "call:/1",
		MaxBytes:   31,
	})
	require.NoError(t, err)
	want := &coagentv1.GetToolCallResponse{
		ToolCall: &coagentv1.ToolCall{
			Id:       "call:/1",
			Name:     "Bash",
			Argument: "exit 2",
			State:    coagentv1.ToolCallState_TOOL_CALL_STATE_FAILED,
		},
		Arguments:            `{"command":"exit 2"}`,
		OmittedArgumentBytes: 7,
		Result:               "exit status 2",
		OmittedResultBytes:   11,
	}
	assert.True(t, proto.Equal(want, response), "all call fields are mapped")
	f.backend.mu.Lock()
	defer f.backend.mu.Unlock()

	assert.Equal(t, []apiCallRead{{sessionID: id, callID: "call:/1", maxBytes: 31}}, f.backend.callReads)
}

func TestWebReads_OutputRowsCarryToolCalls(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	h := f.start(t)
	id := f.root(t, h, "alpha")
	calls, err := json.Marshal([]llmwire.ToolCall{
		{ID: "pending", Name: "read"}, {ID: "completed", Name: "read"}, {ID: "failed", Name: "read"},
	})
	require.NoError(t, err)
	commit, err := f.store.Commit(t.Context(), sessionstore.Commit{
		SessionID: id,
		Messages: []*transcript.Message{
			{Role: llmwire.RoleAssistant, Content: "checking", ToolCalls: calls},
			{Role: llmwire.RoleTool, ToolCallID: "completed", Content: "ok"},
			{Role: llmwire.RoleTool, ToolCallID: "failed", Content: "bad", ToolError: true},
		},
		Outputs: []sessionstore.Output{
			{Type: sessionstore.OutputMessage, Content: "checking", Phase: "reply", MessageRef: 0},
		},
	})
	require.NoError(t, err)
	require.Len(t, commit.Outputs, 1)
	outputID := commit.Outputs[0].OutputID
	outputs := coagentv1connect.NewOutputServiceClient(h.client(t, "Bearer "+f.tokens["alpha"]))

	for _, req := range []*coagentv1.ListOutputRequest{
		{SessionId: id, AfterId: outputID - 1, Limit: 1},
		{SessionId: id, Newest: true, Limit: 1},
	} {
		page, err := outputs.ListOutput(t.Context(), req)
		require.NoError(t, err)
		require.Len(t, page.GetRows(), 1)
		assertCallRow(t, page.GetRows()[0], outputID)
	}

	entry, err := outputs.ReadEntry(t.Context(), &coagentv1.ReadEntryRequest{SessionId: id, Limit: 1})
	require.NoError(t, err)
	require.Len(t, entry.GetRows(), 1)
	assertCallRow(t, entry.GetRows()[0], outputID)
	assertCallRow(t, nextOutput(t, f.tail(t, h, id, outputID-1)), outputID)
}

func assertCallRow(t *testing.T, row *coagentv1.OutputRow, outputID int64) {
	t.Helper()

	assert.Equal(t, outputID, row.GetId())
	require.Len(t, row.GetToolCalls(), 3)

	for i, state := range []coagentv1.ToolCallState{
		coagentv1.ToolCallState_TOOL_CALL_STATE_PENDING,
		coagentv1.ToolCallState_TOOL_CALL_STATE_COMPLETED,
		coagentv1.ToolCallState_TOOL_CALL_STATE_FAILED,
	} {
		assert.Equal(t, state, row.GetToolCalls()[i].GetState())
	}

	assert.Equal(t, "pending", row.GetToolCalls()[0].GetId())
}
