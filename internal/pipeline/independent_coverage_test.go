package pipeline_test

import (
	"slices"

	"github.com/pilat/coagent/internal/pipeline"
)

func (g *oracleGraph) recordGenerated(totals *oracleTotals) {
	for i, connection := range g.document.Connections {
		if connection.Test != nil {
			totals.tests.generated++
		}
		if !g.back[i] {
			continue
		}
		totals.waysBack.generated++
		if g.nested[i] {
			totals.nested.generated++
		}
		if connection.Limit == 0 {
			totals.unlimitedBack.generated++
		}
		if connection.From == connection.To {
			totals.selfLoops.generated++
		}
	}
	for target := range g.size {
		if g.incoming(target) > 1 {
			totals.joins.generated++
		}
	}
}

func (g *oracleGraph) recordMove(history []pipeline.Execution, move pipeline.Move, totals *oracleTotals) {
	for _, block := range move.Start {
		if g.incoming(g.indices[block.Name]) > 1 {
			totals.joins.taken++
		}
	}
	if len(move.Round) == 0 {
		return
	}
	now := g.now(history)
	for _, block := range move.Start {
		if !slices.Contains(move.Round, block.Name) {
			continue
		}
		for i, connection := range g.document.Connections {
			from := g.indices[connection.From]
			if g.back[i] && connection.To == block.Name && now[from] >= 0 &&
				slices.Contains(history[now[from]].Held, block.Name) {
				g.recordTakenBack(i, totals)
				return
			}
		}
	}
}

func (g *oracleGraph) recordTakenBack(index int, totals *oracleTotals) {
	totals.waysBack.taken++
	if g.nested[index] {
		totals.nested.taken++
	}
	connection := g.document.Connections[index]
	if connection.Limit == 0 {
		totals.unlimitedBack.taken++
	}
	if connection.From == connection.To {
		totals.selfLoops.taken++
	}
}
