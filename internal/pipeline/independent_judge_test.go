package pipeline_test

import (
	"fmt"
	"math/bits"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

func (g *oracleGraph) judgement(ended pipeline.Execution, used []int) ([]string, bool) {
	held := []string{}
	exhausted := false
	selected := -1
	smallest := g.size + 1
	for i, connection := range g.document.Connections {
		if connection.From != ended.Block || !oracleOutcome(connection.On, ended.State) || !g.truth[i] {
			continue
		}
		if connection.Limit > 0 && used[i] >= connection.Limit {
			exhausted = true
			continue
		}
		if !g.back[i] {
			held = append(held, connection.To)
			continue
		}
		if size := bits.OnesCount16(g.region(g.indices[connection.To])); size < smallest {
			selected = i
			smallest = size
		}
	}
	if selected >= 0 {
		held = append(held, g.document.Connections[selected].To)
	}
	return held, len(held) == 0 && (exhausted || ended.State == controllerapi.BlockFailed)
}

func (g *oracleGraph) checkEnd(
	ended *pipeline.Execution, history []pipeline.Execution, used []int, totals *oracleTotals,
) error {
	expected, dead := g.judgement(*ended, used)
	held, actualDead := pipeline.Judge(g.document, ended.Block, ended.State, history, pipeline.Values{})
	slices.Sort(held)
	slices.Sort(expected)
	if !slices.Equal(held, expected) || dead != actualDead {
		return fmt.Errorf("judgement mismatch block=%s got=%v/%v want=%v/%v",
			ended.Block, held, actualDead, expected, dead)
	}
	ended.Held = held
	ended.DeadEnd = actualDead
	for i, connection := range g.document.Connections {
		if connection.From != ended.Block {
			continue
		}
		if !slices.Contains(held, connection.To) {
			continue
		}
		if connection.Test != nil {
			totals.tests.taken++
		}
		used[i]++
		if g.back[i] {
			totals.heldBacks++
		}
		if connection.Limit > 0 && used[i] > connection.Limit {
			return fmt.Errorf("limit exceeded: %+v", connection)
		}
	}
	return nil
}

func oracleOutcome(outcome controllerapi.ConnectionOutcome, state controllerapi.BlockState) bool {
	if state == controllerapi.BlockDone {
		return outcome == "" || outcome == controllerapi.OnSuccess || outcome == controllerapi.OnAlways
	}
	if state == controllerapi.BlockFailed {
		return outcome == controllerapi.OnFailure || outcome == controllerapi.OnAlways
	}
	return false
}
