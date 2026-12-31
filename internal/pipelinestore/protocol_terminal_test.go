package pipelinestore

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestRunProtocol_AnEndedRunHasNoRemainingMove(t *testing.T) {
	line := pipelinetest.Connected("AB", ">A", "A>B")
	for _, tc := range []struct {
		name       string
		definition controllerapi.Pipeline
		rows       []protocolRow
		problem    string
	}{
		{
			name: "an eligible block is missing", definition: line, problem: "B should start",
			rows: []protocolRow{{block: "A", state: controllerapi.BlockDone, counted: pipeline.CountedNow, held: []string{"B"}}},
		},
		{
			name: "an eligible block was skipped", definition: line, problem: "B should start",
			rows: []protocolRow{
				{block: "A", state: controllerapi.BlockDone, counted: pipeline.CountedNow, held: []string{"B"}},
				{block: "B", state: controllerapi.BlockSkipped, counted: pipeline.CountedNow},
			},
		},
		{
			name: "a refusal permits a skip", definition: line,
			rows: []protocolRow{
				{block: "A", state: controllerapi.BlockFailed, counted: pipeline.CountedNow},
				{block: "B", state: controllerapi.BlockSkipped, counted: pipeline.CountedNow},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := protocolForDefinition(tc.definition)
			assert.Equal(t, tc.problem, p.terminalProblem(tc.rows))
		})
	}
}

func TestRunProtocol_AnEndedRunHasNoHeldWayBack(t *testing.T) {
	t.Parallel()
	p := protocolForDefinition(pipelinetest.Connected("AB", ">A", "A>B", "B!A/1"))
	rows := []protocolRow{
		{block: "A", state: controllerapi.BlockDone, counted: pipeline.CountedNow, held: []string{"B"}},
		{block: "B", state: controllerapi.BlockFailed, counted: pipeline.CountedNow, held: []string{"A"}},
	}
	assert.Equal(t, "the way back from B to A is still held", p.terminalProblem(rows))
}

func TestRunProtocol_EarlierRowsDoNotKeepTheRunWorking(t *testing.T) {
	t.Parallel()
	p := protocolForDefinition(pipelinetest.Connected("A", ">A", "A!A/1"))
	rows := []protocolRow{
		{block: "A", state: controllerapi.BlockRunning, counted: pipeline.CountedNo},
		{block: "A", state: controllerapi.BlockFailed, counted: pipeline.CountedRound, held: []string{"A"}},
		{block: "A", state: controllerapi.BlockDone, counted: pipeline.CountedNow},
	}
	assert.False(t, slices.ContainsFunc(rows, runsNow))
	assert.Empty(t, p.terminalProblem(rows))
}

func runsNow(row protocolRow) bool {
	return row.counted == pipeline.CountedNow && row.state == controllerapi.BlockRunning
}

func (p *protocol) terminalProblem(rows []protocolRow) string {
	now := make(map[string]protocolRow)
	for _, row := range rows {
		if row.counted == pipeline.CountedNow {
			now[row.block] = row
		}
	}
	for _, block := range p.definition.Blocks {
		row, begun := now[block.Name]
		if (!begun || row.state == controllerapi.BlockSkipped) && p.ready(block.Name, now) {
			return block.Name + " should start"
		}
		if !begun || !row.state.Ended() {
			return block.Name + " was not settled"
		}
	}
	for back := range p.waysBack {
		if slices.Contains(now[back.From].held, back.To) {
			return fmt.Sprintf("the way back from %s to %s is still held", back.From, back.To)
		}
	}
	return ""
}

func (p *protocol) ready(block string, now map[string]protocolRow) bool {
	arrived := false
	for _, connection := range p.definition.Connections {
		if connection.To != block || p.waysBack[connection] {
			continue
		}
		if connection.From == "" {
			arrived = true
			continue
		}
		source, begun := now[connection.From]
		if !begun || !source.state.Ended() || p.canTurn(connection.From, block, now) {
			return false
		}
		if slices.Contains(source.held, block) {
			arrived = true
		} else if p.refuses(connection.From, block, now) {
			return false
		}
	}
	return arrived
}
