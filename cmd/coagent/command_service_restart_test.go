//go:build integration && linux

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
)

func processRestartSignalsCommands(t *testing.T) {
	f := newProcessFixture(t)
	f.start(t)
	client := coagentv1connect.NewPipelineServiceClient(f.client)
	id := processStartRestartCommand(t, f, client)
	processAwaitDeploy(t, f, client, id)
	children := f.remember()
	processSignalWholeService(t, f, children)
	processAssertGone(t, children)
	f.start(t)
	processAssertRestartCommand(t, f, client, id)
}

func processStartRestartCommand(t *testing.T, f *processFixture, client coagentv1connect.PipelineServiceClient) int64 {
	t.Helper()
	discovery := coagentv1connect.NewDiscoveryServiceClient(f.client)
	_, err := discovery.CreateProject(t.Context(), &coagentv1.CreateProjectRequest{WorkDir: f.project})
	require.NoError(t, err)
	saved, err := client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
		WorkDir: f.project,
		Pipeline: &coagentv1.Pipeline{
			Name: "Deploy",
			Blocks: []*coagentv1.Block{
				{
					Name: "Deploy",
					Kind: coagentv1.BlockKind_BLOCK_KIND_BASH,
					Script: "printf 'deploy\\n' >> " + processQuote(
						filepath.Join(f.project, "deploy"),
					) + "; printf ready > " + processQuote(
						filepath.Join(f.project, "deploy-started"),
					) + "; exec sleep 100",
				},
				{
					Name:   "Rollback",
					Kind:   coagentv1.BlockKind_BLOCK_KIND_BASH,
					Script: "printf 'rollback\\n' >> " + processQuote(filepath.Join(f.project, "rollback")),
				},
			},
			Connections: []*coagentv1.Connection{
				{To: "Deploy"},
				{From: "Deploy", To: "Rollback", On: coagentv1.ConnectionOutcome_CONNECTION_OUTCOME_FAILURE},
			},
		},
	})
	require.NoError(t, err)
	require.Empty(t, saved.GetProblems())
	started, err := client.StartRun(t.Context(), &coagentv1.StartRunRequest{
		PipelineId: saved.GetPipeline().GetId(), IdempotencyKey: "restart",
	})
	require.NoError(t, err)
	return started.GetRunId()
}

func processAwaitDeploy(t *testing.T, f *processFixture, client coagentv1connect.PipelineServiceClient, id int64) {
	t.Helper()
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(f.project, "deploy-started"))
		if err == nil {
			return true
		}
		response, readErr := client.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: id})
		require.NoError(t, readErr)
		require.Equal(
			t,
			coagentv1.RunState_RUN_STATE_RUNNING,
			response.GetRun().GetState(),
			"%v; %s",
			response,
			f.logs.String(),
		)
		return false
	}, 15*time.Second, 20*time.Millisecond, "%s", f.logs.String())
}
