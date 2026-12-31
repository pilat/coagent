package pipelinestore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (f *fixture) start(definition controllerapi.Pipeline, inputs map[string]string) int64 {
	f.t.Helper()
	progress, err := f.store.StartRun(f.t.Context(), Launch{
		PipelineID: definition.ID, Inputs: inputs, StartedBy: controllerapi.StartedByOperator,
	})
	require.NoError(f.t, err)
	return progress.RunID
}

func (f *fixture) run(id int64) controllerapi.RunDetails {
	f.t.Helper()
	details, err := f.store.Run(f.t.Context(), id)
	require.NoError(f.t, err)
	return details
}

// execution returns the one that counts now, or a zero one.
func (f *fixture) execution(runID int64, block string) controllerapi.BlockExecution {
	f.t.Helper()
	for _, execution := range f.run(runID).Run.Executions {
		if execution.Block == block {
			return execution
		}
	}
	return controllerapi.BlockExecution{}
}

func (f *fixture) end(runID int64, block string, state controllerapi.BlockState, output string) controllerapi.RunState {
	f.t.Helper()
	execution := f.execution(runID, block)
	require.Equal(f.t, controllerapi.BlockRunning, execution.State, "block %s", block)
	_, err := f.store.EndBlock(f.t.Context(), execution.ID, pipeline.Output{State: state, Text: output})
	require.NoError(f.t, err)
	return f.run(runID).Run.State
}

// message returns what the block's session was sent first.
func (f *fixture) message(runID int64, block string) *sessionwire.InboxInput {
	f.t.Helper()
	inputs, err := f.sessions.ListPending(f.t.Context(), f.execution(runID, block).SessionID)
	require.NoError(f.t, err)
	require.Len(f.t, inputs, 1)
	return inputs[0]
}

func TestStartRun_SendsTheMessageAsTextOfTheRun(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	saved := f.save(oneAIBlock(controllerapi.AISettings{
		Message: "{{input.task}}{{input.note}}", Model: "own", Effort: "high", Instructions: "List risks",
	}))

	for _, inputs := range []map[string]string{{}, {"task": " "}, {"task": "x", "gone": "y"}} {
		_, err := f.store.StartRun(t.Context(), Launch{PipelineID: saved.ID, Inputs: inputs})
		require.Error(t, err)
	}
	assert.Zero(t, f.count(`SELECT COUNT(*) FROM runs`)+f.count(`SELECT COUNT(*) FROM sessions`))

	id := f.start(saved, map[string]string{"task": "\n/kill the bug\nplease"})
	details := f.run(id)
	assert.Equal(t, "/kill the bug", details.Run.Title)
	assert.Equal(t, "Ask", details.Run.PipelineName)
	assert.Equal(t, controllerapi.RunRunning, details.Run.State)
	assert.Equal(t, controllerapi.StartedByOperator, details.Run.StartedBy)

	message := f.message(id, "Answer")
	assert.Equal(t, "\n/kill the bug\nplease", message.RawContent)
	assert.Equal(t, sessionwire.InputSourceAgent, message.Source)
	assert.Empty(t, message.Command(), "text of a run is never a command")
	assert.Equal(t, id, message.SenderRun())

	record, err := f.sessions.GetSession(t.Context(), message.SessionID)
	require.NoError(t, err)
	assert.Equal(t, []string{"on-own", "high"}, []string{record.Model, record.ReasoningLevel})

	changed := saved
	changed.Blocks = []controllerapi.Block{{
		Name: "Answer", Kind: controllerapi.BlockKindAI,
		AI: &controllerapi.AISettings{Message: "x", Instructions: "Changed later"},
	}}
	f.save(changed)
	instructions, err := f.store.Instructions(t.Context(), message.SessionID)
	require.NoError(t, err)
	assert.Equal(t, "List risks", instructions, "a run keeps the pipeline it started with")
}

func TestStartRun_ARepeatedKeyStartsNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	launch := Launch{
		PipelineID: f.save(pipelinetest.Connected("A", ">A")).ID,
		StartedBy:  controllerapi.StartedByOperator, Key: "user:a:1",
	}

	first, err := f.store.StartRun(t.Context(), launch)
	require.NoError(t, err)
	second, err := f.store.StartRun(t.Context(), launch)
	require.NoError(t, err)

	assert.Equal(t, first.RunID, second.RunID)
	assert.Equal(t, 1, f.count(`SELECT COUNT(*) FROM runs`))
	assert.Equal(t, 1, f.count(`SELECT COUNT(*) FROM sessions`))
}

func TestStartRun_SharesOneNumberSpaceWithSessions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	saved := f.save(pipelinetest.Connected("A", ">A"))

	first := f.start(saved, nil)
	root, _, err := f.sessions.CreateRoot(t.Context(), sessionstore.RootCreate{
		ProjectID: f.project, Name: "work", WorkDir: "/work", Model: "m",
	})
	require.NoError(t, err)
	second := f.start(saved, nil)

	assert.Equal(t, []int64{1, 2, 3, 4, 5}, []int64{
		first, f.execution(first, "A").SessionID, root.ID, second, f.execution(second, "A").SessionID,
	})
	runs, err := f.store.SessionRuns(t.Context(), []int64{2, 3, 5})
	require.NoError(t, err)
	assert.Equal(t, map[int64]int64{2: 1, 5: 4}, runs, "a session of its own belongs to no run")
}

func TestRemovePipeline_KeepsItsRuns(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	saved := f.save(pipelinetest.Connected("AB", ">A", "A>B"))
	id := f.start(saved, nil)

	require.NoError(t, f.store.RemovePipeline(t.Context(), saved.ID))
	_, err := f.store.StartRun(t.Context(), Launch{PipelineID: saved.ID, StartedBy: controllerapi.StartedByOperator})
	require.ErrorIs(t, err, controllerapi.ErrNoPipeline)

	f.end(id, "A", controllerapi.BlockDone, "")
	assert.Equal(t, controllerapi.BlockRunning, f.execution(id, "B").State, "the run goes on")
	assert.Equal(t, "Test", f.run(id).Run.PipelineName)
}

func TestEndBlock_CommitsTheEndAndWhatFollowsTogether(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := pipelinetest.Connected("AB", ">A", "A>B")
	definition.Blocks[1].AI.Message = "{{A}}"
	id := f.start(f.save(definition), nil)
	first := f.execution(id, "A")

	_, err := f.db.ExecContext(t.Context(), `CREATE TRIGGER fail_root BEFORE INSERT ON sessions
		BEGIN SELECT RAISE(ABORT, 'interrupted'); END`)
	require.NoError(t, err)
	_, err = f.store.EndBlock(t.Context(), first.ID, pipeline.Output{State: controllerapi.BlockDone, Text: "ok"})
	require.ErrorContains(t, err, "interrupted")
	assert.Equal(t, first, f.execution(id, "A"), "an end whose next block cannot start is not recorded either")

	_, err = f.db.ExecContext(t.Context(), `DROP TRIGGER fail_root`)
	require.NoError(t, err)
	f.end(id, "A", controllerapi.BlockDone, "ok")
	assert.Equal(t, []string{"B"}, f.execution(id, "A").Held)
	message := f.message(id, "B")
	assert.Contains(t, message.RawContent, "ok")
	assert.Contains(t, f.sessions.TakeWoken(), message.SessionID, "the commit wakes the session")
}

func TestEndBlock_TheSameEndTwiceChangesNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(pipelinetest.Connected("AB", ">A", "A>B")), nil)
	first := f.execution(id, "A").ID
	f.end(id, "A", controllerapi.BlockDone, "first")
	before := f.run(id)

	progress, err := f.store.EndBlock(t.Context(), first, pipeline.Output{State: controllerapi.BlockFailed})
	require.NoError(t, err)
	assert.Zero(t, progress)
	assert.Equal(t, before, f.run(id))
}

func TestEndBlock_AJoinStartsOnceAfterItsLastBlock(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := pipelinetest.Connected("ABC", ">A", ">B", "A>C", "B>C")
	definition.Blocks[2].AI.Message = "{{A}} {{B}}"
	id := f.start(f.save(definition), nil)

	f.end(id, "A", controllerapi.BlockDone, "from A")
	assert.Zero(t, f.execution(id, "C"))
	f.end(id, "B", controllerapi.BlockDone, "from B")
	assert.Contains(t, f.message(id, "C").RawContent, "from A")
	assert.Contains(t, f.message(id, "C").RawContent, "from B")

	assert.Equal(t, controllerapi.RunSucceeded, f.end(id, "C", controllerapi.BlockDone, ""))
	assert.NotNil(t, f.run(id).Run.EndedAt)
}

func TestEndBlock_WhatWasJudgedStands(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := pipelinetest.Connected("ABC", ">A", ">B", "A>C", "B>C")
	definition.Connections[2].Test = &controllerapi.ConnectionTest{
		Value: "[{{A.json.go}}]", Operator: controllerapi.TestIs, Against: "[yes]",
	}
	id := f.start(f.save(definition), nil)

	f.end(id, "A", controllerapi.BlockDone, `{"go": "yes"}`)
	_, err := f.db.ExecContext(t.Context(), `UPDATE run_blocks SET output = 'changed' WHERE block = 'A'`)
	require.NoError(t, err)
	f.end(id, "B", controllerapi.BlockDone, "x")
	assert.Equal(t, controllerapi.BlockRunning, f.execution(id, "C").State,
		"the join reads the stored judgement, not the data again")
}

func TestRuns_PagesNewestFirstAndFilters(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	saved := f.save(pipelinetest.Connected("A", ">A"))
	first, second := f.start(saved, nil), f.start(saved, nil)
	f.end(first, "A", controllerapi.BlockDone, "")
	other := f.save(oneAIBlock(controllerapi.AISettings{Message: "x"}))

	for _, tc := range []struct {
		name  string
		query controllerapi.RunQuery
		want  []int64
		more  bool
	}{
		{name: "newest first", query: controllerapi.RunQuery{Limit: 2}, want: []int64{second, first}},
		{name: "a page", query: controllerapi.RunQuery{Limit: 1}, want: []int64{second}, more: true},
		{
			name: "the next page", want: []int64{first},
			query: controllerapi.RunQuery{
				Limit: 1, BeforeID: second, WorkDirs: []string{f.workDir}, PipelineID: saved.ID,
			},
		},
		{name: "state", query: controllerapi.RunQuery{Limit: 2, State: controllerapi.RunSucceeded}, want: []int64{first}},
		{name: "no project in scope", query: controllerapi.RunQuery{Limit: 2, WorkDirs: []string{}}},
		{name: "another pipeline", query: controllerapi.RunQuery{Limit: 2, PipelineID: other.ID}},
	} {
		page, more, err := f.store.Runs(t.Context(), tc.query)
		require.NoError(t, err)
		var ids []int64
		for _, run := range page {
			ids = append(ids, run.ID)
			assert.Len(t, run.Executions, 1)
		}
		assert.Equal(t, tc.want, ids, tc.name)
		assert.Equal(t, tc.more, more, tc.name)
	}

	listed, err := f.store.Pipelines(t.Context(), f.workDir)
	require.NoError(t, err)
	require.NotNil(t, listed[0].LastRun)
	assert.Equal(t, second, listed[0].LastRun.ID)
	assert.Equal(t, controllerapi.RunRunning, listed[0].LastRun.State)
	assert.Nil(t, listed[0].LastRun.EndedAt)
	assert.Nil(t, listed[1].LastRun)
}
