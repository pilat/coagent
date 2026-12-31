//go:build integration && linux

package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
)

const (
	walkPipelineInput  = "input $(touch pipeline-executed) `touch pipeline-executed` 'quoted'\nsecond line"
	walkPipelineAnswer = "answer $(touch pipeline-executed) `touch pipeline-executed` \"quoted\"\nsecond line"
)

func (w *walkState) pipeline(t *testing.T) {
	t.Helper()
	f := w.fixture
	client := coagentv1connect.NewPipelineServiceClient(f.client)
	saved, err := client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
		WorkDir: f.project, Pipeline: walkPipeline(),
	})
	require.NoError(t, err)
	require.Empty(t, saved.GetProblems())
	started, err := client.StartRun(t.Context(), &coagentv1.StartRunRequest{
		PipelineId: saved.GetPipeline().GetId(), Inputs: map[string]string{"task": walkPipelineInput},
		IdempotencyKey: "walk-pipeline",
	})
	require.NoError(t, err)
	run := awaitWalkPipeline(t, client, started.GetRunId())
	require.Equal(t, coagentv1.RunState_RUN_STATE_SUCCEEDED, run.GetState())
	require.Len(t, run.GetExecutions(), 3)
	last := run.GetExecutions()[2]
	require.Equal(t, "After", last.GetBlock())
	require.NotNil(t, last.ExitStatus)
	require.Equal(t, int32(0), last.GetExitStatus())
	output, err := client.GetBlockOutput(t.Context(), &coagentv1.GetBlockOutputRequest{
		ExecutionId: last.GetId(), MaxBytes: 1000,
	})
	require.NoError(t, err)
	require.Equal(t, walkPipelineAnswer, string(output.GetOutput()))
	require.NoFileExists(t, filepath.Join(f.project, "pipeline-executed"))
	var request processModelRequest
	require.NoError(t, json.Unmarshal(w.provider.request("e2e:pipeline"), &request))
	var text strings.Builder
	for _, message := range request.Messages {
		text.WriteString(processMessageText(message.Content))
	}
	require.Contains(
		t,
		text.String(),
		"<block_output block=\"Before\" part=\"log\">\n"+walkPipelineInput+"\n</block_output>",
	)
}

func walkPipeline() *coagentv1.Pipeline {
	return &coagentv1.Pipeline{
		Name:   "Walk commands",
		Inputs: []*coagentv1.PipelineInput{{Name: "task", Required: true}},
		Blocks: []*coagentv1.Block{
			{Name: "Before", Kind: coagentv1.BlockKind_BLOCK_KIND_BASH, Script: `printf %s "$COAGENT_INPUT_TASK"`},
			{Name: "Ask", Kind: coagentv1.BlockKind_BLOCK_KIND_AI, Ai: &coagentv1.AISettings{
				Message: "e2e:pipeline\n{{Before.log}}",
			}},
			{Name: "After", Kind: coagentv1.BlockKind_BLOCK_KIND_BASH, Script: `printf %s "$COAGENT_BLOCK_ASK"`},
		},
		Connections: []*coagentv1.Connection{{To: "Before"}, {From: "Before", To: "Ask"}, {From: "Ask", To: "After"}},
	}
}

func awaitWalkPipeline(t *testing.T, client coagentv1connect.PipelineServiceClient, id int64) *coagentv1.Run {
	t.Helper()
	var run *coagentv1.Run
	require.Eventually(t, func() bool {
		response, err := client.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: id})
		require.NoError(t, err)
		run = response.GetRun()

		return run.GetState() != coagentv1.RunState_RUN_STATE_RUNNING
	}, 60*time.Second, 50*time.Millisecond)

	return run
}
