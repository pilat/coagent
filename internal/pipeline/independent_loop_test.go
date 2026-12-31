package pipeline_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestNext_OracleWaitsForEverySourceInTheLoop(t *testing.T) {
	for _, test := range []struct {
		name, blocks string
		connections  []string
		history      []pipeline.Execution
	}{
		{
			name: "an inner self loop holds", blocks: "ILZ",
			connections: []string{">I", "I>L", "I>Z", "L!L/1", "L!I/1"},
			history: []pipeline.Execution{
				{Block: "I", State: controllerapi.BlockDone, Held: []string{"L", "Z"}, Counted: pipeline.CountedNow},
				{Block: "L", State: controllerapi.BlockFailed, Held: []string{"L"}, Counted: pipeline.CountedNow},
			},
		},
		{
			name: "an inner source has not begun", blocks: "TFGZ",
			connections: []string{">T", "T>F", "T>Z", "F>G", "F!T/2", "G!F/2"},
			history: []pipeline.Execution{
				{Block: "T", State: controllerapi.BlockDone, Held: []string{"F", "Z"}, Counted: pipeline.CountedNow},
				{Block: "F", State: controllerapi.BlockDone, Held: []string{"G"}, Counted: pipeline.CountedNow},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			graph := newOracleGraph(pipelinetest.Connected(test.blocks, test.connections...))
			assert.False(t, graph.ruleFour(graph.indices["Z"], test.history, graph.now(test.history)))
		})
	}
}

func (g *oracleGraph) sourceLoopOpen(source, target int, history []pipeline.Execution, now []int) bool {
	for _, loop := range g.loops {
		if loop&(1<<source) == 0 || loop&(1<<target) != 0 {
			continue
		}
		for i, back := range g.document.Connections {
			from := g.indices[back.From]
			if !g.back[i] || loop&(1<<from) == 0 {
				continue
			}
			if now[from] < 0 || !history[now[from]].State.Ended() ||
				slices.Contains(history[now[from]].Held, back.To) {
				return true
			}
		}
	}
	return false
}

func (g *oracleGraph) headerLoop(header int) uint16 {
	members := uint16(0)
	for i, connection := range g.document.Connections {
		if g.back[i] && g.indices[connection.To] == header {
			members |= g.loopMembers(i)
		}
	}
	return members
}
