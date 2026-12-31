package localapi

import (
	"context"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipelinestore"
)

func TestPipelineService_AppRunRefusalsUsePermissionDenied(t *testing.T) {
	t.Parallel()
	authority := newPipelineAuthority(t, true)
	outside := startAPIRun(t, authority.operator, authority.second.GetId(), "outside")
	theirs := startAPIRun(t, authority.operator, authority.first.GetId(), "theirs")
	own := startAPIRun(t, authority.app, authority.first.GetId(), "own")
	for name, call := range map[string]func() error{
		"outside pipeline": func() error {
			_, err := authority.app.StartRun(t.Context(), &coagentv1.StartRunRequest{
				PipelineId: authority.second.GetId(), IdempotencyKey: "outside", Inputs: map[string]string{"task": "check"},
			})
			return err
		},
		"outside runs": func() error {
			_, err := authority.app.ListRuns(t.Context(), &coagentv1.ListRunsRequest{
				WorkDir: authority.second.GetWorkDir(), Limit: 10,
			})
			return err
		},
		"outside run": func() error {
			_, err := authority.app.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: outside})
			return err
		},
		"outside stop": func() error {
			_, err := authority.app.StopRun(t.Context(), &coagentv1.StopRunRequest{RunId: outside})
			return err
		},
		"another starter": func() error {
			_, err := authority.app.StopRun(t.Context(), &coagentv1.StopRunRequest{RunId: theirs})
			return err
		},
		"run again": func() error {
			_, err := authority.app.RunAgain(t.Context(), &coagentv1.RunAgainRequest{RunId: own, Block: "Lint"})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := call()
			require.Error(t, err)
			assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
		})
	}
	assertRunRefusalsKeepTheirTargets(t, authority, outside, theirs, own)
}

func TestPipelineService_AppCannotDistinguishAMissingPipelineFromOneOutsideScope(t *testing.T) {
	t.Parallel()
	authority := newPipelineAuthority(t, true)
	var messages []string
	for _, id := range []int64{999, authority.second.GetId()} {
		_, err := authority.app.StartRun(t.Context(), &coagentv1.StartRunRequest{
			PipelineId: id, IdempotencyKey: "missing", Inputs: map[string]string{"task": "check"},
		})
		require.Error(t, err)
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
		messages = append(messages, refusalMessage(t, err))
	}
	assert.Equal(t, messages[0], messages[1])
}

func TestPipelineService_RunCallsRefuseUnknownTokens(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	server := f.start(t)
	client := coagentv1connect.NewPipelineServiceClient(server.client(t, "Bearer "+strings.Repeat("unknown", 8)))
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
		"output": func() error {
			_, err := client.GetBlockOutput(t.Context(), &coagentv1.GetBlockOutputRequest{ExecutionId: 1, MaxBytes: 1})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := call()
			require.Error(t, err)
			assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
			assert.Equal(t, "invalid bearer token", refusalMessage(t, err))
		})
	}
}

func (b *apiBackend) StartRun(ctx context.Context, start controllerapi.RunStart, starter string) (int64, error) {
	progress, err := b.pipelines.StartRun(ctx, pipelinestore.Launch{
		PipelineID: start.PipelineID, Inputs: start.Inputs, StartedBy: starter, Key: start.IdempotencyKey,
	})
	return progress.RunID, err
}

func (b *apiBackend) StopRun(ctx context.Context, id int64, _ string) error {
	_, err := b.pipelines.StopRun(ctx, id)
	return err
}

func (b *apiBackend) RunAgain(ctx context.Context, id int64, block string) error {
	_, err := b.pipelines.RunAgain(ctx, id, block)
	return err
}

func startAPIRun(t *testing.T, client coagentv1connect.PipelineServiceClient, id int64, key string) int64 {
	t.Helper()
	started, err := client.StartRun(t.Context(), &coagentv1.StartRunRequest{
		PipelineId: id, IdempotencyKey: key, Inputs: map[string]string{"task": "check"},
	})
	require.NoError(t, err)
	return started.GetRunId()
}

func assertRunRefusalsKeepTheirTargets(t *testing.T, authority pipelineAuthority, outside, theirs, own int64) {
	t.Helper()
	for _, id := range []int64{outside, theirs, own} {
		details, err := authority.operator.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: id})
		require.NoError(t, err)
		assert.Equal(t, coagentv1.RunState_RUN_STATE_RUNNING, details.GetRun().GetState())
		require.Len(t, details.GetExecutions(), 1)
	}
	_, err := authority.app.StopRun(t.Context(), &coagentv1.StopRunRequest{RunId: own})
	require.NoError(t, err)
	details, err := authority.operator.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: own})
	require.NoError(t, err)
	assert.Equal(t, coagentv1.RunState_RUN_STATE_STOPPED, details.GetRun().GetState())
}
