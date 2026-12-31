//go:build integration && linux

package main

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
)

func TestHarnessE2E_ARunWalksCommandsAndAnAIBlock(t *testing.T) {
	const answer = "$(touch executed) `id` \"quoted\"\nsecond line"
	f := newProcessFixture(t)
	f.provider.set(func(request processModelRequest) processModelReply {
		var texts strings.Builder
		for _, message := range request.Messages {
			texts.WriteString(processMessageText(message.Content))
		}
		assert.Contains(t, texts.String(), "<block_output block=\"Count\" part=\"log\">\n4\n</block_output>")
		return processModelReply{Text: answer}
	})
	f.start(t)
	discovery := coagentv1connect.NewDiscoveryServiceClient(f.client)
	_, err := discovery.CreateProject(t.Context(), &coagentv1.CreateProjectRequest{WorkDir: f.project})
	require.NoError(t, err)

	pipelines := coagentv1connect.NewPipelineServiceClient(f.client)
	saved, err := pipelines.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
		WorkDir: f.project, Pipeline: commandWalkDocument(),
	})
	require.NoError(t, err)
	require.Empty(t, saved.GetProblems())
	started, err := pipelines.StartRun(t.Context(), &coagentv1.StartRunRequest{
		PipelineId: saved.GetPipeline().GetId(), Inputs: map[string]string{"task": "four"}, IdempotencyKey: "walk",
	})
	require.NoError(t, err)

	var run *coagentv1.Run
	require.Eventually(t, func() bool {
		response, err := pipelines.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: started.GetRunId()})
		require.NoError(t, err)
		run = response.GetRun()
		return run.GetState() != coagentv1.RunState_RUN_STATE_RUNNING
	}, 60*time.Second, 50*time.Millisecond, "%s", f.logs.String())

	assert.Equal(t, coagentv1.RunState_RUN_STATE_FAILED, run.GetState(), "the last command failed: %v", run)
	require.Len(t, run.GetExecutions(), 3)
	show := run.GetExecutions()[2]
	assert.Equal(t, int32(3), show.GetExitStatus())
	output, err := pipelines.GetBlockOutput(t.Context(), &coagentv1.GetBlockOutputRequest{
		ExecutionId: show.GetId(), MaxBytes: 1000,
	})
	require.NoError(t, err)
	assert.Equal(t, answer, string(output.GetOutput()))
	assert.NoFileExists(t, f.project+"/executed")
}

func commandWalkDocument() *coagentv1.Pipeline {
	return &coagentv1.Pipeline{
		Name: "Walk", Inputs: []*coagentv1.PipelineInput{{Name: "task", Required: true}},
		Blocks: []*coagentv1.Block{
			{
				Name:   "Count",
				Kind:   coagentv1.BlockKind_BLOCK_KIND_BASH,
				Script: `printf %s "$COAGENT_INPUT_TASK" | wc -c`,
			},
			{Name: "Ask", Kind: coagentv1.BlockKind_BLOCK_KIND_AI, Ai: &coagentv1.AISettings{Message: "{{Count.log}}"}},
			{Name: "Show", Kind: coagentv1.BlockKind_BLOCK_KIND_BASH, Script: `printf %s "$COAGENT_BLOCK_ASK"; exit 3`},
		},
		Connections: []*coagentv1.Connection{{To: "Count"}, {From: "Count", To: "Ask"}, {From: "Ask", To: "Show"}},
	}
}
