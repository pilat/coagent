package localapi

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// acceptInput queues one input and promotes it the way the agent loop does, with optional output rows keyed by it.
func (f *apiFixture) acceptInput(
	t *testing.T,
	id int64,
	source sessionwire.InputSource,
	attrs map[string]any,
	outputs ...func(inputID int64) sessionwire.Output,
) {
	t.Helper()
	queued, err := f.store.Enqueue(t.Context(), sessionstore.Input{
		SessionID: id, Source: source, Content: "input", Attributes: attrs,
	})
	require.NoError(t, err)
	commit := sessionwire.Commit{SessionID: id, Accept: []sessionwire.Accept{{
		InputID: queued.Input.ID, State: sessionwire.InputStateAccepted, Content: "input", LinkRef: -1,
		ModelBound: true,
	}}}
	for _, output := range outputs {
		commit.Outputs = append(commit.Outputs, output(queued.Input.ID))
	}
	_, err = f.store.Commit(t.Context(), commit)
	require.NoError(t, err)
}

// A root an orchestrator drove reports that orchestrator as its asker even after a process result and an outcome
// signal reach it; a root the human asked reports the human, and one nobody asked reports no one.
func TestWebReads_ListSessionsNamesTheAsker(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	lead, driven, asked := inProcessRoot(t, f, "alpha"), inProcessRoot(t, f, "alpha"), inProcessRoot(t, f, "alpha")
	f.acceptInput(t, driven, sessionwire.InputSourceAgent,
		map[string]any{sessionwire.InputAttributeSenderSessionID: lead})
	f.acceptInput(t, driven, sessionwire.InputSourceProcess, nil)
	f.acceptInput(t, driven, sessionwire.InputSourceSubagent,
		map[string]any{sessionwire.InputAttributeSignalTargetID: asked})
	f.acceptInput(t, asked, sessionwire.InputSourceUser, nil)

	sessions := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))
	listed, err := sessions.ListSessions(t.Context(), &coagentv1.ListSessionsRequest{})
	require.NoError(t, err)
	type ask struct {
		sender coagentv1.InputSender
		from   int64
	}
	got := map[int64]ask{}
	for _, session := range listed.GetSessions() {
		got[session.GetId()] = ask{session.GetLastAskSender(), session.GetLastAskSenderSessionId()}
	}
	assert.Equal(t, map[int64]ask{
		lead:   {coagentv1.InputSender_INPUT_SENDER_UNSPECIFIED, 0},
		driven: {coagentv1.InputSender_INPUT_SENDER_SESSION, lead},
		asked:  {coagentv1.InputSender_INPUT_SENDER_HUMAN, 0},
	}, got)
}

// The orchestrator's 🔔 row names the root it reports on, read backwards and forwards alike; other rows name none.
func TestWebReads_OutputRowNamesTheSignalledRoot(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	lead, target := inProcessRoot(t, f, "alpha"), inProcessRoot(t, f, "alpha")
	f.acceptInput(t, lead, sessionwire.InputSourceSubagent,
		map[string]any{
			sessionwire.InputAttributeSignalTargetID: target,
			sessionwire.InputAttributeSignalNotice:   "🔔 notice",
		},
		func(inputID int64) sessionwire.Output {
			return sessionwire.Output{
				Type: sessionwire.OutputMessage, Content: "🔔 notice", PersistOnly: true, MessageRef: -1,
				Key: fmt.Sprintf("input:%d:signal", inputID),
			}
		})
	f.append(t, lead, "answer")

	outputs := coagentv1connect.NewOutputServiceClient(inProcessClient(t, f, "alpha"))
	for _, req := range []*coagentv1.ListOutputRequest{
		{SessionId: lead, Limit: 10, Newest: true},
		{SessionId: lead, Limit: 10},
	} {
		page, err := outputs.ListOutput(t.Context(), req)
		require.NoError(t, err)
		got := map[string]int64{}
		for _, row := range page.GetRows() {
			if row.GetType() == coagentv1.OutputType_OUTPUT_TYPE_MESSAGE {
				got[row.GetContent()] = row.GetSignalSessionId()
			}
		}
		assert.Equal(t, map[string]int64{"🔔 notice": target, "answer": 0}, got, "%v", req)
	}
}

// The host's ↪ copy of a coordinator's or an app's message names the input ListInputs lists for it, read backwards,
// forwards and on entry alike; other rows name none.
func TestWebReads_OutputRowNamesTheMirroredInput(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	lead, driven := inProcessRoot(t, f, "alpha"), inProcessRoot(t, f, "alpha")
	sentCopy := func(content string, id *int64) func(int64) sessionwire.Output {
		return func(inputID int64) sessionwire.Output {
			*id = inputID
			return sessionwire.Output{
				Type: sessionwire.OutputMessage, Content: content, PersistOnly: true, MessageRef: -1,
				Key: fmt.Sprintf("input:%d:sent", inputID),
			}
		}
	}
	var fromLead, fromApp int64
	f.acceptInput(t, driven, sessionwire.InputSourceAgent,
		map[string]any{sessionwire.InputAttributeSenderSessionID: lead},
		sentCopy("↪ from lead", &fromLead))
	f.acceptInput(t, driven, sessionwire.InputSourceAgent,
		map[string]any{sessionwire.InputAttributeSenderApp: "bot"},
		sentCopy("↪ from app bot", &fromApp))
	f.append(t, driven, "answer")

	conn := inProcessClient(t, f, "alpha")
	inputs, err := coagentv1connect.NewSessionServiceClient(conn).ListInputs(t.Context(),
		&coagentv1.ListInputsRequest{SessionId: driven, Limit: 10})
	require.NoError(t, err)
	listed := map[int64]coagentv1.InputSender{}
	for _, input := range inputs.GetInputs() {
		listed[input.GetId()] = input.GetSender()
	}
	require.Equal(t, map[int64]coagentv1.InputSender{
		fromLead: coagentv1.InputSender_INPUT_SENDER_SESSION,
		fromApp:  coagentv1.InputSender_INPUT_SENDER_APP,
	}, listed)

	want := map[string]int64{"↪ from lead": fromLead, "↪ from app bot": fromApp, "answer": 0}
	outputs := coagentv1connect.NewOutputServiceClient(conn)
	for _, req := range []*coagentv1.ListOutputRequest{
		{SessionId: driven, Limit: 10, Newest: true},
		{SessionId: driven, Limit: 10},
	} {
		page, err := outputs.ListOutput(t.Context(), req)
		require.NoError(t, err)
		assert.Equal(t, want, messageInputIDs(page.GetRows()), "%v", req)
	}
	entry, err := outputs.ReadEntry(t.Context(), &coagentv1.ReadEntryRequest{SessionId: driven, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, want, messageInputIDs(entry.GetRows()), "ReadEntry")
}

func messageInputIDs(rows []*coagentv1.OutputRow) map[string]int64 {
	got := map[string]int64{}
	for _, row := range rows {
		if row.GetType() == coagentv1.OutputType_OUTPUT_TYPE_MESSAGE {
			got[row.GetContent()] = row.GetInputId()
		}
	}

	return got
}
