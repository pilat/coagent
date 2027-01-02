package agentserver

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/projectchat"
)

func TestProjectCalls_SurviveTheWire(t *testing.T) {
	owner := &protocolToolOwner{text: "output \xff"}
	server := New(&protocolStore{}, nil, nil, owner, owner, nil, nil, nil, nil, nil, nil, nil)
	client := agentclient.New(socketTransport(t, server), openTestTree(t, server, 1))
	save := projectchat.Save{PipelineID: 8, Revision: 4, Document: []byte(`{"name":"Ship"}`)}
	inputs := map[string]string{"task": "add a flag"}

	for _, tc := range []struct {
		want protocolProjectCall
		call func(ctx context.Context) (string, error)
	}{
		{protocolProjectCall{method: "ListPipelines"}, func(ctx context.Context) (string, error) {
			return client.ListPipelines(ctx, 2)
		}},
		{protocolProjectCall{method: "ReadPipeline", name: "Ship"}, func(ctx context.Context) (string, error) {
			return client.ReadPipeline(ctx, 2, "Ship")
		}},
		{protocolProjectCall{method: "SavePipeline", save: save}, func(ctx context.Context) (string, error) {
			return client.SavePipeline(ctx, 2, save)
		}},
		{
			protocolProjectCall{method: "ListRuns", name: "Ship", state: "failed"},
			func(ctx context.Context) (string, error) { return client.ListRuns(ctx, 2, "Ship", "failed") },
		},
		{
			protocolProjectCall{method: "ReadRun", target: 12, name: "Lint"},
			func(ctx context.Context) (string, error) { return client.ReadRun(ctx, 2, 12, "Lint", 0) },
		},
		{
			protocolProjectCall{method: "StartRun", name: "Ship", inputs: inputs},
			func(ctx context.Context) (string, error) { return client.StartRun(ctx, 2, "Ship", inputs) },
		},
		{protocolProjectCall{method: "StopRun", target: 12}, func(ctx context.Context) (string, error) {
			return client.StopRun(ctx, 2, 12)
		}},
		{
			protocolProjectCall{method: "SendToBlock", target: 13, text: "hello"},
			func(ctx context.Context) (string, error) { return client.SendToBlock(ctx, 2, 13, "hello") },
		},
	} {
		t.Run(tc.want.method, func(t *testing.T) {
			owner.reset()
			owner.err = nil
			text, err := tc.call(t.Context())
			require.NoError(t, err)
			assert.Equal(t, "output \uFFFD", text)
			tc.want.caller = 2
			require.Len(t, owner.recorded(), 1)
			assert.Equal(t, tc.want, owner.recorded()[0].project)

			owner.err = errors.New("this session is not the chat of its project")
			_, err = tc.call(t.Context())
			require.EqualError(t, err, "this session is not the chat of its project")
		})
	}
}
