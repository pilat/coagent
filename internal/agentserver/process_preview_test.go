package agentserver

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestProcessPreview_IsBoundedOnTheServer(t *testing.T) {
	for _, test := range []struct {
		name   string
		status string
		text   string
		want   sessionwire.OutputPreview
	}{
		{
			name:   "text",
			status: sessionwire.PreviewText,
			text:   strings.Repeat("x", sessionwire.OutputPreviewBytes+1),
			want: sessionwire.OutputPreview{
				Status: sessionwire.PreviewText,
				Text:   strings.Repeat("x", sessionwire.OutputPreviewBytes),
			},
		},
		{
			name:   "UTF8 boundary",
			status: sessionwire.PreviewText,
			text:   strings.Repeat("x", sessionwire.OutputPreviewBytes-1) + "界",
			want: sessionwire.OutputPreview{
				Status: sessionwire.PreviewText,
				Text:   strings.Repeat("x", sessionwire.OutputPreviewBytes-1),
			},
		},
		{name: "empty", status: sessionwire.PreviewEmpty, text: "discard", want: sessionwire.OutputPreview{Status: sessionwire.PreviewEmpty}},
		{name: "binary", status: sessionwire.PreviewBinaryOmitted, text: "discard", want: sessionwire.OutputPreview{Status: sessionwire.PreviewBinaryOmitted}},
		{name: "unknown", status: "invented", text: "discard", want: sessionwire.OutputPreview{Status: sessionwire.PreviewBinaryOmitted}},
	} {
		t.Run(test.name, func(t *testing.T) {
			ledger := &protocolProcesses{process: sessionwire.Process{ID: "bgp_1_2", SessionID: 1}}
			server, control, token, ctx := controlFixture(t)
			server.processes = ledger
			client := agentclient.New(socketTransport(t, server), token)
			_, err := client.FinalizeProcess(ctx, 1, ledger.process.ID, sessionwire.ProcessEnd{
				State: sessionwire.ProcessStateCompleted,
				Preview: sessionwire.OutputPreview{
					Status: test.status,
					Text:   test.text,
				},
			})
			require.NoError(t, err)
			assert.Equal(t, test.want, ledger.end.Preview)
			stream := attachControl(ctx, t, control)
			defer stream.Close()
			result := make(chan recoveredPreviews, 1)
			go func() {
				previews, err := server.RecoverProcesses(ctx, 1, []sessionwire.Process{ledger.process})
				result <- recoveredPreviews{previews: previews, err: err}
			}()
			request, err := stream.Receive()
			require.NoError(t, err)
			_, err = control.Answer(ctx, &agentv1.AnswerRequest{
				RequestId: request.GetRequestId(),
				Previews: []*agentv1.ProcessPreview{{
					ProcessId: ledger.process.ID,
					Status:    test.status,
					Text:      test.text,
				}},
			})
			require.NoError(t, err)
			got := <-result
			require.NoError(t, got.err)
			assert.Equal(t, test.want, got.previews[ledger.process.ID])
		})
	}
}

func TestEnd_DropsAnAttachedControlAndKeepsAFailedStartsCause(t *testing.T) {
	server, client, token, _ := controlFixture(t)
	stream := attachControl(t.Context(), t, client)
	defer stream.Close()
	server.End(token, ErrAgentEnded)
	assert.Nil(t, server.treeControl(1))
	failed := openTestTree(t, server, 1)
	cause := NewStartError(assert.AnError)
	server.End(failed, cause)
	commands := server.treeControl(1)
	require.NotNil(t, commands)
	require.ErrorIs(t, commands.err, cause)
	successor := openTestTree(t, server, 1)
	current := server.treeControl(1)
	other := agentv1connect.NewAgentServiceClient(bearerClient(socketTransport(t, server), successor))
	next := attachControl(t.Context(), t, other)
	defer next.Close()
	server.End(failed, cause)
	assert.Same(t, current, server.treeControl(1))
	server.End(successor, ErrAgentEnded)
	assert.Nil(t, server.treeControl(1))
}
