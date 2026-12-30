package pipeline

import "github.com/pilat/coagent/internal/controllerapi"

// start is the source of connections from the start of the run.
const start = ""

type connectionEnds struct {
	from, to string
}

func declaresBlock(definition controllerapi.Pipeline, name string) bool {
	for _, block := range definition.Blocks {
		if block.Name == name {
			return true
		}
	}

	return false
}

func declaredGraph(definition controllerapi.Pipeline) controllerapi.Pipeline {
	graph := definition
	graph.Connections = nil
	declared := make(map[string]bool)
	seen := make(map[connectionEnds]bool)

	for _, block := range definition.Blocks {
		declared[block.Name] = true
	}

	for _, connection := range definition.Connections {
		if connection.To == start || !declared[connection.To] ||
			(connection.From != start && !declared[connection.From]) {
			continue
		}

		pair := connectionEnds{from: connection.From, to: connection.To}
		if seen[pair] {
			continue
		}

		seen[pair] = true

		graph.Connections = append(graph.Connections, connection)
	}

	return graph
}

// earlier returns every block that some path leads from to this one; a block on a cycle is earlier than itself.
func earlier(definition controllerapi.Pipeline, block string) map[string]bool {
	return reach(definition, block, func(c controllerapi.Connection) (string, string) { return c.To, c.From })
}

// later returns every block that some path leads to from this one, which may be the start.
func later(definition controllerapi.Pipeline, block string) map[string]bool {
	return reach(definition, block, func(c controllerapi.Connection) (string, string) { return c.From, c.To })
}

func reach(
	definition controllerapi.Pipeline,
	block string,
	ends func(controllerapi.Connection) (near, far string),
) map[string]bool {
	found := make(map[string]bool)
	pending := []string{block}

	for len(pending) > 0 {
		at := pending[0]
		pending = pending[1:]

		for _, connection := range definition.Connections {
			near, far := ends(connection)
			if near != at || far == start || found[far] {
				continue
			}

			found[far] = true

			pending = append(pending, far)
		}
	}

	return found
}

func keep(definition controllerapi.Pipeline, wanted func(controllerapi.Connection) bool) controllerapi.Pipeline {
	kept := definition
	kept.Connections = nil

	for _, connection := range definition.Connections {
		if wanted(connection) {
			kept.Connections = append(kept.Connections, connection)
		}
	}

	return kept
}
