package pipeline

import (
	"maps"

	"github.com/pilat/coagent/internal/controllerapi"
)

// paths is what the connections of a pipeline say about the order of its blocks. None of it is stored.
type paths struct {
	// ahead is the pipeline without its ways back: the order in which one round goes through the blocks.
	ahead controllerapi.Pipeline
	back  []controllerapi.Connection
	// loops holds, by the target of ways back, the blocks that lead to their sources without passing the target.
	// Ways back to one block make one loop, and an inner loop lies wholly in the outer, or they'd wait for each other.
	loops map[string]map[string]bool
	// after holds, by block, what lies ahead of it.
	after map[string]map[string]bool
}

func findPaths(definition controllerapi.Pipeline) paths {
	found := paths{
		ahead: definition, loops: make(map[string]map[string]bool), after: make(map[string]map[string]bool),
	}
	found.ahead.Connections = nil

	reached := later(definition, start)
	avoiding := make(map[string]map[string]bool)

	for _, connection := range definition.Connections {
		target := connection.To
		if avoiding[target] == nil {
			around := keep(definition, func(c controllerapi.Connection) bool { return c.To != target })
			avoiding[target] = later(around, start)
		}

		// A way back leads to a block that every path from the start to its source has passed.
		if reached[connection.From] && !avoiding[target][connection.From] {
			found.back = append(found.back, connection)
		} else {
			found.ahead.Connections = append(found.ahead.Connections, connection)
		}
	}

	for _, back := range found.back {
		loop := earlier(keep(definition, func(c controllerapi.Connection) bool { return c.To != back.To }), back.From)
		loop[back.From] = true
		loop[back.To] = true
		maps.Copy(loop, found.loops[back.To])
		found.loops[back.To] = loop
	}

	for _, block := range definition.Blocks {
		found.after[block.Name] = later(found.ahead, block.Name)
	}

	return found
}

// round returns the target of a way back and everything after it. Other ways back do not count: an inner one must
// not begin a round of the blocks around it.
func (p paths) round(target string) map[string]bool {
	blocks := maps.Clone(p.after[target])
	blocks[target] = true

	return blocks
}

// covers reports whether the block belongs to the round of the target.
func (p paths) covers(target, block string) bool { return target == block || p.after[target][block] }
