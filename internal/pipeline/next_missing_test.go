package pipeline

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestNext_RunRulesMissingFromTheTable(t *testing.T) {
	t.Parallel()
	loop := pipelinetest.Connected("ABC", ">A", "A>B", "B>C", "C!A/2")
	limited := pipelinetest.Connected("AB", ">A", "A>B/1")
	join := pipelinetest.Connected("ABCD", ">A", ">B", "A>C", "B>C", "C>D")
	join.Connections[2].Test = &controllerapi.ConnectionTest{
		Value: "no", Operator: controllerapi.TestIs, Against: "yes",
	}
	sideBySide := pipelinetest.Connected("ABC", ">A", ">B", ">C")
	repair := pipelinetest.Connected("LFP", ">L", "L>P", "L!F/2", "F>L")
	testNextCases(t, []nextCase{
		{
			name: "a stop inside a loop settles the rest", definition: loop,
			executions: "A:done>B B:stopped", skip: "C", state: nextStopped,
		},
		{
			name: "a limit outside a cycle is an ordinary connection", definition: limited,
			executions: "A:done>B", start: "B", state: nextRunning,
		},
		{
			name: "a false test before a join refuses the join", definition: join,
			executions: "A:done B:done>C", skip: "CD", state: nextSucceeded,
		},
		{
			name: "running beats a stop and a dead end", definition: sideBySide,
			executions: "A:running B:stopped C:failed!", state: nextRunning,
		},
		{
			name: "running beats a dead end", definition: sideBySide,
			executions: "A:running B:done C:failed!", state: nextRunning,
		},
		{
			name: "running beats a stop", definition: sideBySide,
			executions: "A:running B:stopped C:done", state: nextRunning,
		},
		{
			name: "a real earlier execution does not prevent a skip", definition: repair,
			executions: "~L:failed>F ~F:done>L L:done>P", start: "P", skip: "F", state: nextRunning,
		},
	})
}

func TestNext_ABlockOutsideAReturnLoopWaits(t *testing.T) {
	t.Parallel()
	definition := pipelinetest.Connected("TLM", ">T", "T>L", "T>M", "M!T/1")
	testNextCases(t, []nextCase{
		{
			name: "L waits outside the loop while M can return", definition: definition,
			executions: "T:done>L,M", start: "M", state: nextRunning,
		},
		{
			name: "the held return starts T before L ever starts", definition: definition,
			executions: "T:done>L,M M:failed>T", start: "T", round: "L M T", state: nextRunning,
		},
	})
}

func TestNext_AWayBackCanHaveItsLimitElsewhere(t *testing.T) {
	t.Parallel()
	definition := pipelinetest.Connected("ABC", ">A", "A>C", "C>B/2", "B>C")
	require.Empty(t, Validate(definition, anyModel, func(string) error { return nil }, anyModel))
	routes := findPaths(definition)
	require.Len(t, routes.back, 1)
	assert.Equal(t, "B", routes.back[0].From)
	assert.Equal(t, "C", routes.back[0].To)
	assert.Zero(t, routes.back[0].Limit)
	testNextCases(t, []nextCase{{
		name: "a bounded forward connection limits an unbounded way back", definition: definition,
		executions: "A:done>C C:done>B B:done>C", start: "C", round: "B C", state: nextRunning,
	}})
}

func TestNext_ASkipKeepsTheEarlierExecution(t *testing.T) {
	t.Parallel()
	definition := pipelinetest.Connected("LFP", ">L", "L>P", "L!F/2", "F>L")
	history := executed("~L:failed>F ~F:done>L L:done>P")
	earlier := history[1]
	after := follow(definition, history)
	assert.Equal(t, earlier, after[1])
	var fixes []Execution
	for _, execution := range after {
		if execution.Block == "F" {
			fixes = append(fixes, execution)
		}
	}
	require.Len(t, fixes, 2)
	assert.Equal(t, controllerapi.BlockDone, fixes[0].State)
	assert.Equal(t, CountedRound, fixes[0].Counted)
	assert.Equal(t, controllerapi.BlockSkipped, fixes[1].State)
	assert.Equal(t, CountedNow, fixes[1].Counted)
}

func assertNextRunResolved(t *testing.T, definition controllerapi.Pipeline, executions []Execution) {
	t.Helper()
	now := slices.DeleteFunc(slices.Clone(executions), func(e Execution) bool { return e.Counted != CountedNow })
	require.Len(t, now, len(definition.Blocks), "each block ends or is skipped once: %+v", executions)
	current := make(map[string]Execution)
	for _, execution := range now {
		require.NotContains(t, current, execution.Block)
		current[execution.Block] = execution
	}
	routes := findPaths(definition)
	for _, block := range definition.Blocks {
		execution, found := current[block.Name]
		require.True(t, found, "block %s was never resolved", block.Name)
		require.True(t, execution.State.Ended(), "block %s did not end", block.Name)
		if execution.State == controllerapi.BlockSkipped {
			assert.False(t, randomEligible(routes, current, block.Name), "eligible block %s never started", block.Name)
		}
	}
	move := Next(definition, executions)
	assert.True(t, move.State.Ended())
	assert.Empty(t, move.Start)
	assert.Empty(t, move.Round)
	assert.Empty(t, move.Skip)
}

func randomEligible(routes paths, current map[string]Execution, block string) bool {
	arrived := false
	for _, connection := range routes.ahead.Connections {
		if connection.To != block {
			continue
		}
		if connection.From == "" {
			arrived = true
			continue
		}
		source, found := current[connection.From]
		if !found || !source.State.Ended() {
			return false
		}
		if slices.Contains(source.Held, block) {
			arrived = true
		} else if randomRefused(routes, current, connection.From, block) {
			return false
		}
	}
	return arrived
}

func randomRefused(routes paths, current map[string]Execution, source, target string) bool {
	pending := []string{source}
	seen := make(map[string]bool)
	for len(pending) > 0 {
		block := pending[0]
		pending = pending[1:]
		if seen[block] {
			continue
		}
		seen[block] = true
		execution := current[block]
		if execution.State != controllerapi.BlockSkipped {
			if !slices.ContainsFunc(execution.Held, func(held string) bool {
				return held == target || routes.after[held][target]
			}) {
				return true
			}
			continue
		}
		for _, connection := range routes.ahead.Connections {
			if connection.To == block && connection.From != "" {
				pending = append(pending, connection.From)
			}
		}
	}
	return false
}

func walkMissingRandomFeatures(t *testing.T, coverage *nextRandomCoverage) {
	t.Helper()
	source := rand.New(rand.NewPCG(7, 1))
	walked := 0
	for attempt := 0; walked < 250 && attempt < 10000; attempt++ {
		definition, connections := randomPipelineWithConditions(source, attempt)
		if len(Validate(definition, anyModel, config.CheckBoxImage, anyModel)) > 0 {
			continue
		}
		walked++
		coverage.pipelines++
		routes := findPaths(definition)
		coverage.observeDefinition(definition, routes)
		executions := walkRandomPipeline(t, source, definition, connections, routes, coverage)
		assertNextRunResolved(t, definition, executions)
	}
	require.Equal(t, 250, walked)
}

func randomPipelineWithConditions(source *rand.Rand, sequence int) (controllerapi.Pipeline, []string) {
	var definition controllerapi.Pipeline
	var connections []string
	if sequence%4 == 0 {
		connections = []string{">L", "L>P", "L!F/3", "F>L"}
		definition = pipelinetest.Connected("LPF", connections...)
	} else {
		definition, connections = randomPipeline(source)
	}
	for i := range definition.Connections {
		if definition.Connections[i].From == "" || source.IntN(3) != 0 {
			continue
		}
		value := "no"
		if source.IntN(2) == 0 {
			value = "yes"
		}
		definition.Connections[i].Test = &controllerapi.ConnectionTest{
			Value: value, Operator: controllerapi.TestIs, Against: "yes",
		}
		connections[i] += " [" + value + " is yes]"
	}
	return definition, connections
}
