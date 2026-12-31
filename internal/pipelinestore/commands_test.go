package pipelinestore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

func TestCommands_AreHandedOutWithTheirDataAndLog(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	saved := f.save(commandPipeline())
	progress, err := f.store.StartRun(t.Context(), Launch{PipelineID: saved.ID})
	require.NoError(t, err)
	require.Len(t, progress.Commands, 1)
	command := progress.Commands[0]
	assert.Equal(t, "make", command.Script)
	assert.Equal(t, f.workDir, command.WorkDir)
	id := progress.RunID

	assertCommandLog(t, f, command)

	status := 0
	progress, err = f.store.EndBlock(t.Context(), command.ExecutionID, pipeline.Output{
		State: controllerapi.BlockDone, Text: "done", Errors: "warning", ErrorsCut: true, ExitStatus: &status,
	})
	require.NoError(t, err)
	require.Len(t, progress.Commands, 1)
	assert.Equal(t, map[string]string{
		"COAGENT_BLOCK_MAKE": "done", "COAGENT_BLOCK_MAKE_ERRORS": "warning", "COAGENT_BLOCK_MAKE_STATUS": "0",
	}, progress.Commands[0].Environment)
	f.end(id, "Check", controllerapi.BlockDone, "")
	assertCommandMessage(t, f, id)

	stopped, err := f.store.StopRun(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, []int64{f.execution(id, "Show").ID}, stopped.Executions)
	runs, err := f.store.ExecutionRuns(t.Context(), stopped.Executions[0])
	require.NoError(t, err)
	assert.False(t, runs)
}

func TestCommands_KeepTheImageOfTheStoredRun(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := commandPipeline()
	definition.Image = "team/first:stable"
	saved := f.save(definition)
	progress, err := f.store.StartRun(t.Context(), Launch{PipelineID: saved.ID})
	require.NoError(t, err)
	require.Len(t, progress.Commands, 1)
	first := progress.Commands[0]
	assert.Equal(t, definition.Image, first.Image)
	saved.Image = "team/second:stable"
	f.save(saved)
	f.open()
	progress, err = f.store.EndBlock(t.Context(), first.ExecutionID, pipeline.Output{State: controllerapi.BlockDone})
	require.NoError(t, err)
	require.Len(t, progress.Commands, 1)
	assert.Equal(t, "Check", f.execution(progress.RunID, "Check").Block)
	assert.Equal(t, definition.Image, progress.Commands[0].Image)
}

func TestBlockOutput_RefusesSkippedExecutions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(commandPipeline()), nil)
	output, err := f.store.BlockOutput(t.Context(), f.execution(id, "Make").ID, 10)
	require.NoError(t, err, "an actual command has a readable log before its first byte")
	assert.Empty(t, output.Content)
	assert.Zero(t, output.OmittedBytes)
	f.end(id, "Make", controllerapi.BlockFailed, "failed")
	for _, block := range []string{"Check", "Tell", "Show"} {
		execution := f.execution(id, block)
		require.Equal(t, controllerapi.BlockSkipped, execution.State)
		_, err := f.store.BlockOutput(t.Context(), execution.ID, 10)
		assert.ErrorIs(t, err, controllerapi.ErrNoBlockOutput, "%s never started", block)
	}
}

func commandPipeline() controllerapi.Pipeline {
	return controllerapi.Pipeline{
		Name: "Build",
		Blocks: []controllerapi.Block{
			{Name: "Make", Kind: controllerapi.BlockKindBash, Script: "make"},
			{Name: "Check", Kind: controllerapi.BlockKindPython, Script: "check"},
			{Name: "Tell", Kind: controllerapi.BlockKindAI, AI: &controllerapi.AISettings{
				Message: "{{Make.log}} {{Make}} {{Make.errors}} {{Check.status}}",
			}},
			{Name: "Show", Kind: controllerapi.BlockKindBash, Script: "show"},
		},
		Connections: []controllerapi.Connection{
			{To: "Make"},
			{From: "Make", To: "Check"},
			{From: "Check", To: "Tell"},
			{From: "Tell", To: "Show", Test: &controllerapi.ConnectionTest{
				Value: "{{Tell.log}}", Operator: controllerapi.TestIs, Against: "an answer",
			}},
		},
	}
}

func assertCommandLog(t *testing.T, f *fixture, command Command) {
	t.Helper()
	const log = "compiling\nwarning\ndone\n"
	require.NoError(t, f.store.SaveLog(t.Context(), command.ExecutionID, []byte(log), int64(len(log)+100)))
	output, err := f.store.BlockOutput(t.Context(), command.ExecutionID, len("done\n"))
	require.NoError(t, err)
	assert.Equal(t, "done\n", string(output.Content))
	assert.Equal(t, int64(100+len(log)-len("done\n")), output.OmittedBytes)
}

func assertCommandMessage(t *testing.T, f *fixture, id int64) {
	t.Helper()
	message := f.message(id, "Tell").RawContent
	assert.Contains(
		t,
		message,
		"<block_output block=\"Make\" part=\"log\" cut=\"the beginning is missing\">\ncompiling\nwarning\ndone\n</block_output>",
	)
	assert.Contains(t, message, "part=\"errors\" cut=\"the beginning is missing\">\nwarning")
	assert.Contains(t, message, "done", "the state stands for a status that is not known")

	session := f.execution(id, "Tell")
	_, err := f.store.BlockOutput(t.Context(), session.ID, 10)
	require.ErrorIs(t, err, controllerapi.ErrNoBlockOutput)
	f.end(id, "Tell", controllerapi.BlockDone, "an answer")
	assert.Equal(t, controllerapi.BlockRunning, f.execution(id, "Show").State, "the log of an AI block is its answer")
}
