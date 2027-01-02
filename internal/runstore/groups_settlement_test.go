package runstore

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

func TestForEach_GoesOnAfterARestartInTheMiddleOfAnItem(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(eachTicket(false)), nil)
	f.end(id, "S", controllerapi.BlockDone, "one\ntwo")
	f.endInside(id, 1, "D", done(""))
	f.endInside(id, 1, "L", done("ok"))
	f.endInside(id, 2, "D", done(""))

	f.open()
	running, err := f.store.RunningExecutions(t.Context())
	require.NoError(t, err)
	require.Len(t, running, 1, "the group is not among what a restart has interrupted")
	assert.Equal(t, "L", running[0].Block)
	f.endInside(id, 2, "L", done("ok"))
	assert.Equal(t, controllerapi.BlockDone, f.execution(id, "E").State)
	assert.Equal(t, 1, f.inside(id, 1, "D").Attempt)
}

func TestForEach_StopRunStopsTheGroupAndItCanGoOn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(eachTicket(false)), nil)
	f.end(id, "S", controllerapi.BlockDone, "one\ntwo")
	f.endInside(id, 1, "D", done(""))
	f.endInside(id, 1, "L", done("ok"))
	session := f.inside(id, 2, "D").SessionID

	stopped, err := f.store.StopRun(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, []int64{session}, stopped.Sessions)
	f.open()
	running, err := f.store.RunningExecutions(t.Context())
	require.NoError(t, err)
	assert.Empty(t, running)
	assert.Zero(t, f.count(`SELECT COUNT(*) FROM run_blocks WHERE state = 'running'`))

	_, err = f.store.RunAgain(t.Context(), id, "E", 0)
	require.NoError(t, err)
	assert.NotEqual(t, session, f.inside(id, 2, "D").SessionID)
	assert.Equal(t, 1, f.inside(id, 1, "D").Attempt)
}

func TestForEach_AListThatCannotBeReadStartsNothing(t *testing.T) {
	t.Parallel()
	for list, want := range map[string]string{
		strings.Repeat("x\n", 101):                    "has 101 items; at most 100 fit",
		strings.Repeat("x", HandedOnBytes) + "\nlast": "its beginning was cut off",
	} {
		f := newFixture(t)
		id := f.start(f.save(eachTicket(true)), nil)
		f.end(id, "S", controllerapi.BlockDone, list)
		group := f.execution(id, "E")
		assert.Equal(t, controllerapi.BlockFailed, group.State)
		assert.Contains(t, group.Reason, want)
		assert.Zero(t, f.count(`SELECT COUNT(*) FROM run_blocks WHERE group_id IS NOT NULL`))
		assert.Equal(t, controllerapi.BlockRunning, f.execution(id, "R").State, "its failure leads on")
	}

	f := newFixture(t)
	id := f.start(f.save(eachTicket(false)), nil)
	f.end(id, "S", controllerapi.BlockDone, "\n \n")
	assert.Equal(t, controllerapi.BlockDone, f.execution(id, "E").State, "nothing to do is no failure")
	assert.Contains(t, f.message(id, "R").RawContent, "\n[]\n")
}

func TestForEach_AResultNeverLosesItsFirstItems(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := eachTicket(false)
	definition.Blocks[1].Group.ForEach.Format = controllerapi.ListJSON
	id := f.start(f.save(definition), nil)
	f.end(id, "S", controllerapi.BlockDone, `[{"id":1},{"id":2},{"id":3}]`)
	for item := 1; item <= 3; item++ {
		f.endInside(id, item, "D", done(""))
		f.endInside(id, item, "L", done(strings.Repeat("é<", 9000)))
	}
	var text string
	require.NoError(t, f.db.QueryRowContext(t.Context(),
		`SELECT output FROM run_blocks WHERE id = ?`, f.execution(id, "E").ID).Scan(&text))
	assert.LessOrEqual(t, len(text), HandedOnBytes)
	var results []struct {
		Item struct{ ID int }
		Cut  bool
	}
	require.NoError(t, json.Unmarshal([]byte(text), &results))
	require.Len(t, results, 3)
	assert.Equal(t, 1, results[0].Item.ID)
	assert.True(t, results[0].Cut)
}

func TestForEach_KeepsTheItemJSONInItsResult(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := eachTicket(false)
	definition.Inputs = []controllerapi.PipelineInput{{Name: "todo"}}
	each := definition.Blocks[1].Group.ForEach
	each.List, each.Format = "{{input.todo}}", controllerapi.ListJSON
	const item = `{"b":"<1>&","a":2}`
	id := f.start(f.save(definition), map[string]string{"todo": "[" + item + "]"})
	f.end(id, "S", controllerapi.BlockDone, "")
	f.endInside(id, 1, "D", done(""))
	f.endInside(id, 1, "L", done("clean"))

	output, err := f.store.HandedOn(t.Context(), f.execution(id, "E").ID)
	require.NoError(t, err)

	var results []struct{ Item json.RawMessage }
	require.NoError(t, json.Unmarshal([]byte(output), &results))
	require.Len(t, results, 1)

	if got := string(results[0].Item); got != item {
		t.Errorf("item JSON = %q, want %q", got, item)
	}
}

func TestGroup_WithoutAListRunsOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := eachTicket(false)
	definition.Blocks[1].Group.ForEach = nil
	definition.Blocks[1].Group.Blocks[0].AI.Message = "Do {{S}}"
	id := f.start(f.save(definition), nil)
	f.end(id, "S", controllerapi.BlockDone, "x")
	f.endInside(id, 1, "D", done(""))
	f.endInside(id, 1, "L", done("clean"))
	assert.Equal(t, controllerapi.BlockDone, f.execution(id, "E").State)
	assert.Contains(t, f.message(id, "R").RawContent, "<block_output block=\"E\">\nclean\n</block_output>")
	f.end(id, "R", controllerapi.BlockDone, "")
	_, err := f.store.RunAgain(t.Context(), id, "L", 0)
	require.NoError(t, err, "its only pass needs no number")
}

func TestForEach_AWayBackReadsTheListAgain(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := eachTicket(false)
	definition.Connections = append(definition.Connections,
		controllerapi.Connection{From: "E", To: "S", On: controllerapi.OnFailure, Limit: 1})
	definition.Connections[2].On = controllerapi.OnSuccess
	id := f.start(f.save(definition), nil)
	f.end(id, "S", controllerapi.BlockDone, "one")
	f.endInside(id, 1, "D", failed("no key"))
	assert.Equal(t, controllerapi.BlockRunning, f.execution(id, "S").State)
	for _, execution := range f.run(id).Executions[:3] {
		assert.True(t, execution.Earlier, "the inside belongs to the round of its group")
	}

	f.end(id, "S", controllerapi.BlockDone, "two")
	assert.Equal(t, []string{"two"}, f.execution(id, "E").Items)
	assert.Equal(t, 1, f.inside(id, 1, "D").Attempt, "each round counts for itself")
	f.endInside(id, 1, "D", done(""))
	f.endInside(id, 1, "L", done(""))
	assert.Equal(t, controllerapi.BlockRunning, f.execution(id, "R").State)
}

func TestForEach_AStoppedItemStopsTheGroupAlsoWhenOthersWouldGoOn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(eachTicket(true)), nil)
	f.end(id, "S", controllerapi.BlockDone, "one\ntwo")
	f.endInside(id, 1, "D", pipeline.Output{State: controllerapi.BlockStopped, Reason: "its session was stopped"})
	group := f.execution(id, "E")
	assert.Equal(t, controllerapi.BlockStopped, group.State)
	assert.Equal(t, "item 1 of 2 stopped at D: its session was stopped", group.Reason)
	assert.Equal(t, controllerapi.RunStopped, f.run(id).Run.State)
}

func TestForEach_AGroupThatEndsAtOnceLeavesItsNeighboursAlone(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := eachTicket(false)
	definition.Inputs = []controllerapi.PipelineInput{{Name: "todo"}}
	definition.Blocks[1].Group.ForEach.List = "{{input.todo}}"
	definition.Connections = []controllerapi.Connection{
		{To: "E"},
		{To: "S"},
		{From: "E", To: "R"},
		{From: "S", To: "R"},
	}
	id := f.start(f.save(definition), nil)
	assert.Equal(t, controllerapi.BlockDone, f.execution(id, "E").State)
	assert.Equal(t, controllerapi.BlockRunning, f.execution(id, "S").State)
	assert.Len(t, f.run(id).Executions, 2, "each block started once, and the join waits")
	f.end(id, "S", controllerapi.BlockDone, "")
	assert.Equal(t, controllerapi.BlockRunning, f.execution(id, "R").State)
}

func TestForEach_AnUnfinishedItemNeverEndsTheGroupAsDone(t *testing.T) {
	t.Parallel()
	for state, want := range map[controllerapi.BlockState]string{
		controllerapi.BlockStopped: "item 3 of 3 stopped at D",
		controllerapi.BlockFailed:  "item 3 of 3 failed at D",
	} {
		f := newFixture(t)
		id := f.start(f.save(eachTicket(true)), nil)
		f.end(id, "S", controllerapi.BlockDone, "one\ntwo\nthree")
		f.endInside(id, 1, "D", done(""))
		f.endInside(id, 1, "L", done("first"))
		f.endInside(id, 2, "D", failed(""))
		f.endInside(id, 3, "D", failed(""))
		f.end(id, "R", controllerapi.BlockDone, "")

		_, err := f.store.RunAgain(t.Context(), id, "D", 3)
		require.NoError(t, err)
		f.endInside(id, 3, "D", pipeline.Output{State: state})
		if state == controllerapi.BlockFailed {
			assert.Equal(t, controllerapi.BlockRunning, f.inside(id, 2, "D").State, "the other unfinished item follows")
			f.endInside(id, 2, "D", done(""))
			f.endInside(id, 2, "L", done("second"))
		} else {
			assert.Equal(t, controllerapi.BlockSkipped, f.execution(id, "R").State)
		}
		group := f.execution(id, "E")
		assert.Equal(t, state, group.State)
		assert.Equal(t, want, group.Reason)
		text, err := f.store.HandedOn(t.Context(), group.ID)
		require.NoError(t, err)
		assert.Contains(t, text, `{"item":"three","state":"`+string(state)+`"`)
		assert.Equal(t, state == controllerapi.BlockFailed, strings.Contains(text, `"item":"two"`))
	}
}

func TestForEach_StopRunAfterAnItemEndsStopsTheUndispatchedCommand(t *testing.T) {
	f, id := groupWithCommandAtWork(t)
	progress := f.endInside(id, 1, "L", done("first"))
	require.Len(t, progress.Commands, 1)
	item := f.inside(id, 2, "L")
	require.Equal(t, item.ID, progress.Commands[0].ExecutionID)
	require.Equal(t, controllerapi.BlockRunning, item.State)

	checkStoppedGroupCommand(t, f, id, item)
	assert.Equal(t, controllerapi.BlockDone, f.inside(id, 1, "L").State)
	assert.Zero(t, f.inside(id, 3, "L").ID)
}

func TestForEach_StopRunBeforeAnItemEndsLeavesTheNextItemWaiting(t *testing.T) {
	f, id := groupWithCommandAtWork(t)
	checkStoppedGroupCommand(t, f, id, f.inside(id, 1, "L"))
	assert.Zero(t, f.inside(id, 2, "L").ID)
}

func groupWithCommandAtWork(t *testing.T) (*fixture, int64) {
	t.Helper()
	f := newFixture(t)
	definition := eachTicket(true)
	group := definition.Blocks[1].Group
	group.Blocks = group.Blocks[1:2]
	group.Connections = []controllerapi.Connection{{To: "L"}}
	id := f.start(f.save(definition), nil)
	f.end(id, "S", controllerapi.BlockDone, "one\ntwo\nthree")
	require.Equal(t, controllerapi.BlockRunning, f.inside(id, 1, "L").State)
	return f, id
}

func checkStoppedGroupCommand(t *testing.T, f *fixture, id int64, item controllerapi.BlockExecution) {
	t.Helper()
	stopped, err := f.store.StopRun(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, Stopped{Executions: []int64{item.ID}}, stopped)
	before := f.run(id)
	assert.Equal(t, controllerapi.RunStopped, before.Run.State)
	assert.Equal(t, controllerapi.BlockStopped, f.execution(id, "E").State)
	assert.Equal(t, controllerapi.BlockStopped, f.inside(id, item.Item, "L").State)
	runs, err := f.store.ExecutionRuns(t.Context(), item.ID)
	require.NoError(t, err)
	assert.False(t, runs)

	progress, err := f.store.EndBlock(t.Context(), item.ID, done("late answer"))
	require.NoError(t, err)
	assert.Empty(t, progress)
	assert.Equal(t, before, f.run(id))
}
