package pipeline

import "github.com/pilat/coagent/internal/controllerapi"

func withoutWaysBack(definition controllerapi.Pipeline) controllerapi.Pipeline {
	found := definition
	found.Connections = nil

	reached := later(definition, start)
	avoiding := make(map[string]map[string]bool)

	for _, connection := range definition.Connections {
		target := connection.To
		if avoiding[target] == nil {
			around := keep(definition, func(c controllerapi.Connection) bool { return c.To != target })
			avoiding[target] = later(around, start)
		}

		// A way back leads to a block that every path from the start to its source has passed.
		if !reached[connection.From] || avoiding[target][connection.From] {
			found.Connections = append(found.Connections, connection)
		}
	}

	return found
}
