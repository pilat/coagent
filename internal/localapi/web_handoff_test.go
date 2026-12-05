package localapi

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/sessionstore"
)

// acceptInput queues one input and promotes it the way the agent loop does, with optional output rows keyed by it.
func (f *apiFixture) acceptInput(
	t *testing.T,
	id int64,
	source sessionstore.InputSource,
	attrs map[string]any,
	outputs ...func(inputID int64) sessionstore.Output,
) {
	t.Helper()
	queued, err := f.store.Enqueue(t.Context(), sessionstore.Input{
		SessionID: id, Source: source, Content: "input", Attributes: attrs,
	})
	require.NoError(t, err)
	commit := sessionstore.Commit{SessionID: id, Accept: []sessionstore.Accept{{
		InputID: queued.Input.ID, State: sessionstore.InputStateAccepted, Content: "input", LinkRef: -1,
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
	f.acceptInput(t, driven, sessionstore.InputSourceAgent,
		map[string]any{sessionstore.InputAttributeSenderSessionID: lead})
	f.acceptInput(t, driven, sessionstore.InputSourceProcess, nil)
	f.acceptInput(t, driven, sessionstore.InputSourceSubagent,
		map[string]any{sessionstore.InputAttributeSignalTargetID: asked})
	f.acceptInput(t, asked, sessionstore.InputSourceUser, nil)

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
	f.acceptInput(t, lead, sessionstore.InputSourceSubagent,
		map[string]any{
			sessionstore.InputAttributeSignalTargetID: target,
			sessionstore.InputAttributeSignalNotice:   "🔔 notice",
		},
		func(inputID int64) sessionstore.Output {
			return sessionstore.Output{
				Type: sessionstore.OutputMessage, Content: "🔔 notice", PersistOnly: true, MessageRef: -1,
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
