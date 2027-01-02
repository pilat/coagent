package runstore

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

// eachTicket is List -> Each(Do -> Lint, Lint !-> Fix at most twice -> Lint) -> Report always.
func eachTicket(goOn bool) controllerapi.Pipeline {
	inside := pipelinetest.Connected("DLF", ">D", "D>L", "L!F/2", "F>L")
	inside.Blocks[0].AI = &controllerapi.AISettings{Message: "Do {{item}}", Instructions: "Be brief"}
	inside.Blocks[1] = controllerapi.Block{Name: "L", Kind: controllerapi.BlockKindBash, Script: "lint"}
	whole := pipelinetest.Connected("SER", ">S", "S>E", "E*R")
	whole.Blocks[1] = controllerapi.Block{
		Name: "E", Kind: controllerapi.BlockKindGroup,
		Group: &controllerapi.GroupSettings{
			ForEach: &controllerapi.ForEach{List: "{{S}}", GoOn: goOn},
			Blocks:  inside.Blocks, Connections: inside.Connections,
		},
	}
	whole.Blocks[2].AI = &controllerapi.AISettings{Message: "{{E}}"}
	return whole
}

// inside returns the newest execution of a block for one item of the run's group.
func (f *fixture) inside(runID int64, item int, block string) controllerapi.BlockExecution {
	f.t.Helper()
	var found controllerapi.BlockExecution
	for _, execution := range f.run(runID).Executions {
		if execution.Item == item && execution.Block == block && !execution.Earlier {
			found = execution
		}
	}
	return found
}

func (f *fixture) endInside(runID int64, item int, block string, end pipeline.Output) Progress {
	f.t.Helper()
	execution := f.inside(runID, item, block)
	require.Equal(f.t, controllerapi.BlockRunning, execution.State, "item %d, block %s", item, block)
	progress, err := f.store.EndBlock(f.t.Context(), execution.ID, end)
	require.NoError(f.t, err)
	return progress
}

// listed returns the newest run as a list of runs shows it.
func (f *fixture) listed() controllerapi.Run {
	f.t.Helper()
	runs, _, err := f.store.Runs(f.t.Context(), controllerapi.RunQuery{Limit: 1})
	require.NoError(f.t, err)
	require.Len(f.t, runs, 1)
	return runs[0]
}

func done(text string) pipeline.Output {
	return pipeline.Output{State: controllerapi.BlockDone, Text: text}
}

func failed(reason string) pipeline.Output {
	return pipeline.Output{State: controllerapi.BlockFailed, Reason: reason}
}

func (f *fixture) firstMessage(sessionID int64) string {
	f.t.Helper()
	inputs, err := f.sessions.ListPending(f.t.Context(), sessionID)
	require.NoError(f.t, err)
	require.Len(f.t, inputs, 1)
	return inputs[0].RawContent
}

func TestForEach_CarriesOutOneItemAfterAnother(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(eachTicket(false)), nil)
	f.end(id, "S", controllerapi.BlockDone, "one\n\n  two \n")

	assert.Contains(t, f.firstMessage(f.inside(id, 1, "D").SessionID),
		"Do <block_output block=\"S\" item=\"1\">\none\n</block_output>")
	assert.Zero(t, f.inside(id, 2, "D").ID, "the second item waits")
	listed := f.listed().Executions
	require.Len(t, listed, 3, "a list of runs shows the block at work inside the group")
	assert.Equal(t, []any{"D", 1, listed[1].ID}, []any{listed[2].Block, listed[2].Item, listed[2].GroupID})
	assert.Nil(t, listed[1].Items)
	instructions, err := f.store.Instructions(t.Context(), f.inside(id, 1, "D").SessionID)
	require.NoError(t, err)
	assert.Equal(t, "Be brief", instructions)
	record, err := f.sessions.GetSession(t.Context(), f.inside(id, 1, "D").SessionID)
	require.NoError(t, err)
	assert.Equal(t, "D, item 1", record.Attributes[controllerapi.SessionAttributeTitle])

	progress := f.endInside(id, 1, "D", done("did one"))
	require.Len(t, progress.Commands, 1)
	assert.Equal(t, "one", progress.Commands[0].Environment["COAGENT_ITEM"])
	assert.Equal(t, "did one", progress.Commands[0].Environment["COAGENT_BLOCK_D"])
	assert.Equal(t, "one\n\n  two ", progress.Commands[0].Environment["COAGENT_BLOCK_S"], "it reads what came before")

	// The limit of two holds for each item anew.
	for range 2 {
		f.endInside(id, 1, "L", failed("bad"))
		f.endInside(id, 1, "F", done("fixed"))
	}
	assert.Equal(t, 3, f.inside(id, 1, "L").Attempt)
	listed = f.listed().Executions
	assert.Equal(t, 3, listed[len(listed)-1].Attempt, "a list of runs counts what it leaves out")
	f.endInside(id, 1, "L", done("clean"))
	progress = f.endInside(id, 2, "D", done(""))
	assert.Equal(t, "two", progress.Commands[0].Environment["COAGENT_ITEM"])
	assert.Empty(t, progress.Commands[0].Environment["COAGENT_BLOCK_L"], "another item's output is not seen")
	assert.Equal(t, 1, f.inside(id, 2, "L").Attempt)
	f.endInside(id, 2, "L", failed("bad"))
	assert.Equal(t, controllerapi.BlockRunning, f.inside(id, 2, "F").State)
	f.endInside(id, 2, "F", done("fixed"))
	f.endInside(id, 2, "L", done("clean too"))

	assert.Equal(t, controllerapi.BlockDone, f.execution(id, "E").State)
	assert.Contains(t, f.message(id, "R").RawContent, `[{"item":"one","state":"done","block":"L","output":"clean"},`+
		`{"item":"two","state":"done","block":"L","output":"clean too"}]`)
	assert.Equal(t, []string{"one", "two"}, f.run(id).Executions[1].Items)
	assert.Equal(t, controllerapi.RunSucceeded, f.end(id, "R", controllerapi.BlockDone, ""))
	assert.Len(t, f.listed().Executions, 3, "what has ended inside a group is left out of a list")
}

func TestForEach_AFailedItemStopsTheGroupOrNot(t *testing.T) {
	t.Parallel()
	for _, goOn := range []bool{false, true} {
		f := newFixture(t)
		id := f.start(f.save(eachTicket(goOn)), nil)
		f.end(id, "S", controllerapi.BlockDone, "one\ntwo")
		f.endInside(id, 1, "D", failed("no key"))
		want := `[{"item":"one","state":"failed","block":"D","output":"","errors":"no key"}]`
		reason := "item 1 of 2 failed at D: no key"
		if goOn {
			assert.Equal(t, controllerapi.BlockRunning, f.execution(id, "E").State)
			f.endInside(id, 2, "D", done(""))
			f.endInside(id, 2, "L", done("ok"))
			want = strings.TrimSuffix(want, "]") + `,{"item":"two","state":"done","block":"L","output":"ok"}]`
		}
		group := f.execution(id, "E")
		assert.Equal(t, controllerapi.BlockFailed, group.State)
		assert.Equal(t, reason, group.Reason)
		assert.Contains(t, f.message(id, "R").RawContent, want)
	}
}

func TestForEach_ContinuesWithTheUnfinishedItemsOnly(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(eachTicket(true)), nil)
	f.end(id, "S", controllerapi.BlockDone, "one\ntwo\nthree")
	f.endInside(id, 1, "D", done(""))
	f.endInside(id, 1, "L", done("first"))
	f.endInside(id, 2, "D", failed("no key"))
	f.endInside(id, 3, "D", done(""))
	f.endInside(id, 3, "L", done("third"))
	f.end(id, "R", controllerapi.BlockDone, "")
	first, group := f.inside(id, 1, "L").ID, f.execution(id, "E").ID

	_, err := f.store.RunAgain(t.Context(), id, "E", 0)
	require.NoError(t, err)
	assert.Equal(t, controllerapi.RunRunning, f.run(id).Run.State)
	assert.Equal(t, group, f.execution(id, "E").ID)
	assert.Equal(t, first, f.inside(id, 1, "L").ID, "a finished item is not carried out again")
	assert.Zero(t, f.execution(id, "R").ID, "what came after the group is replaced")
	f.endInside(id, 2, "D", done(""))
	f.endInside(id, 2, "L", done("second"))
	assert.Equal(t, controllerapi.BlockDone, f.execution(id, "E").State)
	assert.Contains(
		t,
		f.message(id, "R").RawContent,
		`"output":"second"},{"item":"three","state":"done","block":"L","output":"third"}]`,
	)
	f.end(id, "R", controllerapi.BlockDone, "")

	_, err = f.store.RunAgain(t.Context(), id, "E", 0)
	require.NoError(t, err)
	assert.NotEqual(t, group, f.execution(id, "E").ID, "a group that is done begins anew")
}

func TestForEach_ContinuesInsideAnItem(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(eachTicket(false)), nil)
	f.end(id, "S", controllerapi.BlockDone, "one\ntwo\nthree")
	f.endInside(id, 1, "D", done(""))
	f.endInside(id, 1, "L", done("ok"))
	f.endInside(id, 2, "D", done("paid for"))
	for range 2 {
		f.endInside(id, 2, "L", failed("bad"))
		f.endInside(id, 2, "F", done(""))
	}
	f.endInside(id, 2, "L", failed("bad"))
	f.end(id, "R", controllerapi.BlockDone, "")
	did := f.inside(id, 2, "D").ID

	for _, item := range []int{0, 4} {
		_, err := f.store.RunAgain(t.Context(), id, "L", item)
		require.ErrorContains(t, err, `group "E" has the items 1 to 3`)
	}
	_, err := f.store.RunAgain(t.Context(), id, "L", 3)
	require.ErrorContains(t, err, `has not come to a block "L"`)
	progress, err := f.store.RunAgain(t.Context(), id, "L", 2)
	require.NoError(t, err)
	require.Len(t, progress.Commands, 1)
	assert.Equal(t, did, f.inside(id, 2, "D").ID, "what came before it in the item stays")
	assert.Equal(t, 4, f.inside(id, 2, "L").Attempt)
	f.endInside(id, 2, "L", done("ok"))
	assert.Equal(t, controllerapi.BlockRunning, f.inside(id, 3, "D").State, "then the group goes on")
}

func TestForEach_AnOuterWayBackKeepsReplacedItemsReplaced(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := eachTicket(false)
	definition.Connections[2].On = controllerapi.OnSuccess
	definition.Connections = append(definition.Connections,
		controllerapi.Connection{From: "E", To: "S", On: controllerapi.OnSuccess, Limit: 1})
	id := f.start(f.save(definition), nil)
	f.end(id, "S", controllerapi.BlockDone, "first")
	f.endInside(id, 1, "D", failed("no key"))
	replaced := f.inside(id, 1, "D").ID

	_, err := f.store.RunAgain(t.Context(), id, "E", 0)
	require.NoError(t, err)
	kept := f.inside(id, 1, "D").ID
	require.NotEqual(t, replaced, kept)
	f.endInside(id, 1, "D", done(""))
	f.endInside(id, 1, "L", done("clean"))
	require.Equal(t, controllerapi.BlockRunning, f.execution(id, "S").State)
	for execution, want := range map[int64]pipeline.Counted{replaced: pipeline.CountedNo, kept: pipeline.CountedRound} {
		var counted pipeline.Counted
		require.NoError(t, f.db.QueryRowContext(t.Context(),
			`SELECT counted FROM run_blocks WHERE id = ?`, execution).Scan(&counted))
		assert.Equal(t, want, counted)
	}
}
