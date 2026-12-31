package pipeline_test

import (
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
)

type oracleGraph struct {
	document controllerapi.Pipeline
	size     int
	indices  map[string]int
	all      []uint16
	full     []uint16
	forward  []uint16
	reach    []uint16
	back     []bool
	nested   []bool
	truth    []bool
	loops    []uint16
}

func newOracleGraph(document controllerapi.Pipeline) oracleGraph {
	graph := oracleGraph{
		document: document, size: len(document.Blocks), indices: make(map[string]int),
		all: make([]uint16, len(document.Blocks)+1), forward: make([]uint16, len(document.Blocks)+1),
	}
	graph.indices[""] = graph.size
	for i, block := range document.Blocks {
		graph.indices[block.Name] = i
	}
	for _, connection := range document.Connections {
		graph.all[graph.indices[connection.From]] |= 1 << graph.indices[connection.To]
	}
	graph.full = oracleClosure(graph.all, -1)
	graph.classifyConnections()
	graph.reach = oracleClosure(graph.forward, -1)
	graph.classifyNested()
	for header := range graph.size {
		graph.loops = append(graph.loops, graph.headerLoop(header))
	}
	return graph
}

func oracleClosure(adjacency []uint16, omitted int) []uint16 {
	closure := slices.Clone(adjacency)
	for i := range closure {
		if i == omitted {
			closure[i] = 0
		} else if omitted >= 0 {
			closure[i] &^= 1 << omitted
		}
	}
	for middle := range closure {
		for from := range closure {
			if closure[from]&(1<<middle) != 0 {
				closure[from] |= closure[middle]
			}
		}
	}
	return closure
}

func (g *oracleGraph) classifyConnections() {
	for _, connection := range g.document.Connections {
		from := g.indices[connection.From]
		to := g.indices[connection.To]
		avoiding := oracleClosure(g.all, to)
		back := from != g.size && avoiding[g.size]&(1<<from) == 0
		g.back = append(g.back, back)
		g.truth = append(g.truth, oracleTestPasses(connection.Test))
		if !back {
			g.forward[from] |= 1 << to
		}
	}
}

func (g *oracleGraph) classifyNested() {
	g.nested = make([]bool, len(g.back))
	for inner := range g.back {
		if !g.back[inner] {
			continue
		}
		inside := g.loopMembers(inner)
		for outer := range g.back {
			if !g.back[outer] || g.document.Connections[inner].To == g.document.Connections[outer].To {
				continue
			}
			outside := g.loopMembers(outer)
			if inside != outside && inside&outside == inside {
				g.nested[inner] = true
			}
		}
	}
}

func (g *oracleGraph) loopMembers(connection int) uint16 {
	edge := g.document.Connections[connection]
	header := g.indices[edge.To]
	latch := g.indices[edge.From]
	avoiding := oracleClosure(g.all, header)
	members := uint16(1<<header | 1<<latch)
	for from := range g.size {
		if avoiding[from]&(1<<latch) != 0 {
			members |= 1 << from
		}
	}
	return members
}

func (g *oracleGraph) region(header int) uint16 {
	return g.reach[header] | (1 << header)
}

func (g *oracleGraph) leads(held []string, target int) bool {
	for _, next := range held {
		if g.region(g.indices[next])&(1<<target) != 0 {
			return true
		}
	}
	return false
}

func (g *oracleGraph) incoming(target int) int {
	count := 0
	for i, connection := range g.document.Connections {
		if !g.back[i] && g.indices[connection.To] == target {
			count++
		}
	}
	return count
}
