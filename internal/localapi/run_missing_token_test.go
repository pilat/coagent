package localapi

import (
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
)

func TestPipelineService_RunCallsRefuseMissingTokens(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	server := f.start(t)
	client := coagentv1connect.NewPipelineServiceClient(server.client(t, ""))
	for name, call := range map[string]func() error{
		"start": func() error {
			_, err := client.StartRun(t.Context(), &coagentv1.StartRunRequest{PipelineId: 1, IdempotencyKey: "start"})
			return err
		},
		"list": func() error {
			_, err := client.ListRuns(t.Context(), &coagentv1.ListRunsRequest{Limit: 1})
			return err
		},
		"get": func() error {
			_, err := client.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: 1})
			return err
		},
		"stop": func() error {
			_, err := client.StopRun(t.Context(), &coagentv1.StopRunRequest{RunId: 1})
			return err
		},
		"again": func() error {
			_, err := client.RunAgain(t.Context(), &coagentv1.RunAgainRequest{RunId: 1, Block: "Lint"})
			return err
		},
		"block output": func() error {
			_, err := client.GetBlockOutput(t.Context(), &coagentv1.GetBlockOutputRequest{ExecutionId: 1, MaxBytes: 10})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := call()
			require.Error(t, err)
			assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
			assert.Equal(t, "missing bearer token", refusalMessage(t, err))
		})
	}
}
