package localapi

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/controllerapi"
)

type pipelineStub struct {
	controllerapi.Controller
	controllerapi.ChatFocusController
	saved    controllerapi.Pipeline
	problems []controllerapi.PipelineProblem
	start    controllerapi.RunStart
	query    controllerapi.RunQuery
	details  controllerapi.RunDetails
}

func TestSavePipeline_CarriesTheWholeDocumentBothWays(t *testing.T) {
	t.Parallel()
	stub := &pipelineStub{}
	client := pipelineClient(t, stub)
	want := fullPipeline()

	response, err := client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
		WorkDir: "/work", Pipeline: pipelineRow(want),
	})
	require.NoError(t, err)
	assert.Equal(t, want, stub.saved)
	assert.Equal(t, want.Blocks, sentPipeline(response.GetPipeline()).Blocks)
	assert.Empty(t, response.GetProblems())
	assert.Nil(t, response.GetPipeline().GetBlocks()[1].GetPosition(), "an absent position stays absent")
	assert.Equal(t, want.Image, response.GetPipeline().GetImage())
	want.Blocks[1].Position = &controllerapi.BlockPosition{}
	response, err = client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
		WorkDir: "/work", Pipeline: pipelineRow(want),
	})
	require.NoError(t, err)
	require.NotNil(t, response.GetPipeline().GetBlocks()[1].GetPosition(), "zero is a real position")
	assert.Equal(t, want, stub.saved)

	assertPipelineRefusalMappings(t, stub, client)
}

func (*pipelineStub) Successor(context.Context, int64) (int64, error) { return 0, nil }

func (s *pipelineStub) SavePipeline(
	_ context.Context, workDir string, definition controllerapi.Pipeline,
) (controllerapi.Pipeline, []controllerapi.PipelineProblem, error) {
	definition.WorkDir = workDir
	s.saved = definition
	return definition, s.problems, nil
}

func pipelineClient(t *testing.T, stub *pipelineStub) coagentv1connect.PipelineServiceClient {
	t.Helper()
	transport, err := NewInProcess(t.Context(), apiStubFactory{control: stub}).Transport("alpha")
	require.NoError(t, err)
	return coagentv1connect.NewPipelineServiceClient(connect.NewClient(transport))
}

func fullPipeline() controllerapi.Pipeline {
	return controllerapi.Pipeline{
		ID: 3, Revision: 7, WorkDir: "/work", Name: "Repair", Image: "team/box:stable",
		Inputs:    []controllerapi.PipelineInput{{Name: "task", Required: true, Multiline: true, Help: "What to do"}},
		Schedules: []controllerapi.PipelineSchedule{},
		Blocks: []controllerapi.Block{
			{
				Name: "Fix", Kind: controllerapi.BlockKindAI, Position: &controllerapi.BlockPosition{X: -5, Y: 40},
				AI: &controllerapi.AISettings{Model: "m", Effort: "high", Instructions: "i", Message: "{{Lint}}"},
			},
			{Name: "Lint", Kind: controllerapi.BlockKindBash, Script: "make lint"},
			{Name: "Py", Kind: controllerapi.BlockKindPython, Script: "print()"},
			{Name: "Js", Kind: controllerapi.BlockKindJavaScript, Script: "0"},
		},
		Connections: []controllerapi.Connection{
			{To: "Lint", On: controllerapi.OnSuccess},
			{From: "Lint", To: "Fix", On: controllerapi.OnFailure, Limit: 3},
			{From: "Fix", To: "Lint", On: controllerapi.OnAlways, Test: &controllerapi.ConnectionTest{
				Value: "{{Fix}}", Operator: controllerapi.TestContainsNot, Against: "give up",
			}},
			{From: "Lint", To: "Py", On: controllerapi.OnSuccess},
			{From: "Py", To: "Js", On: controllerapi.OnSuccess},
		},
	}
}

func assertPipelineRefusalMappings(t *testing.T, stub *pipelineStub, client coagentv1connect.PipelineServiceClient) {
	t.Helper()

	stub.problems = []controllerapi.PipelineProblem{{Block: "Fix", ConnectionTo: "Lint", Text: "Set a limit."}}
	response, err := client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
		WorkDir: "/work", Pipeline: &coagentv1.Pipeline{
			Blocks:      []*coagentv1.Block{{Name: "New", Kind: 99}},
			Connections: []*coagentv1.Connection{{To: "New"}, {From: "New", To: "New", On: 99}},
		},
	})
	require.NoError(t, err)
	assert.Nil(t, response.GetPipeline())
	assert.Equal(t, "Fix", response.GetProblems()[0].GetBlock())
	assert.Equal(t, "Lint", response.GetProblems()[0].GetConnectionTo())
	assert.Equal(
		t,
		controllerapi.BlockKind("99"),
		stub.saved.Blocks[0].Kind,
		"an unknown kind is left for Validate to refuse",
	)
	assert.Equal(t, controllerapi.OnSuccess, stub.saved.Connections[0].On)
	assert.Equal(t, controllerapi.ConnectionOutcome("99"), stub.saved.Connections[1].On)
}

func TestPipelineRow_ServesWhatUndoesTheLastSave(t *testing.T) {
	t.Parallel()
	before := fullPipeline()
	saved := controllerapi.Pipeline{ID: 3, Revision: 7, SavedBy: controllerapi.SavedByChat, Previous: &before}

	row := pipelineRow(saved)
	assert.Equal(t, coagentv1.PipelineAuthor_PIPELINE_AUTHOR_PROJECT_CHAT, row.GetSavedBy())
	undo := sentPipeline(row.GetPrevious())
	before.WorkDir = ""
	assert.Equal(t, before, undo)
	assert.Nil(t, pipelineRow(before).GetPrevious())
	assert.Equal(t, coagentv1.RunStarter_RUN_STARTER_PROJECT_CHAT, runStarter(controllerapi.StartedByChat))
}
