package pipeline

import (
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
)

var (
	outcomes = []controllerapi.ConnectionOutcome{
		"", controllerapi.OnSuccess, controllerapi.OnFailure, controllerapi.OnAlways,
	}
	operators = []controllerapi.TestOperator{
		controllerapi.TestIs, controllerapi.TestIsNot, controllerapi.TestContains, controllerapi.TestContainsNot,
		controllerapi.TestGreater, controllerapi.TestLess,
	}
)

func (v *validator) checkConnections() {
	seen := make(map[connectionEnds]bool)

	for _, connection := range v.definition.Connections {
		if connection.To == start {
			v.report(v.group, "A connection from %q leads into the start of %s.", connection.From, v.origin())
		} else if !declaresBlock(*v.graph, connection.To) {
			v.badDestination(connection)
		}

		if !declaresBlock(*v.graph, connection.From) && connection.From != start {
			if v.group == "" {
				v.reportConnection(connection, "A connection comes from %q, which is no block.", connection.From)
			} else {
				v.reportConnection(
					connection,
					"A connection comes from %q, which is not inside group %q.",
					connection.From,
					v.group,
				)
			}
		}

		pair := connectionEnds{from: connection.From, to: connection.To}
		if seen[pair] {
			v.reportConnection(connection, "There is more than one connection from %q.", connection.From)
		}

		seen[pair] = true

		v.checkCondition(connection)
	}
}

func (v *validator) badDestination(connection controllerapi.Connection) {
	switch {
	case v.group == "":
		v.reportConnection(connection, "A connection leads to %q, which is no block.", connection.To)
	case connection.From == start:
		v.addProblem(v.group, connection.To,
			"A connection from the start of group %q leads to %q, which is not inside it.", v.group, connection.To)
	default:
		v.reportConnection(
			connection,
			"A connection leads to %q, which is not inside group %q.",
			connection.To,
			v.group,
		)
	}
}

func (v *validator) checkCondition(connection controllerapi.Connection) {
	if !slices.Contains(outcomes, connection.On) {
		v.reportConnection(connection, "There is no outcome called %q.", connection.On)
	}

	if connection.Limit < 0 || connection.Limit > maxLimit {
		v.reportConnection(connection, "A limit is 1 to %d times.", maxLimit)
	}

	if connection.From == start {
		if (connection.On != "" && connection.On != controllerapi.OnSuccess) || connection.Test != nil ||
			connection.Limit != 0 {
			v.reportConnection(connection, "A connection from the start of %s has no condition.", v.origin())
		}

		return
	}

	if connection.Test == nil {
		return
	}

	if !slices.Contains(operators, connection.Test.Operator) {
		v.reportConnection(connection, "There is no comparison called %q.", connection.Test.Operator)
	}

	if len(connection.Test.Value) > maxTextBytes || len(connection.Test.Against) > maxTextBytes {
		v.reportConnection(connection, "A side of a test takes at most %d bytes.", maxTextBytes)
	}

	known := v.known(connection.From)
	if declaresBlock(*v.graph, connection.From) {
		known[connection.From] = true
	}

	v.checkReferences("The test after "+connection.From, connection.Test.Value, known,
		func(format string, args ...any) { v.reportConnection(connection, format, args...) })
}

// origin names what a connection without a source begins with.
func (v *validator) origin() string {
	if v.group != "" {
		return "the group"
	}

	return "the run"
}

func (v *validator) checkPaths() {
	graph := *v.graph
	reached := later(graph, start)

	for _, block := range v.definition.Blocks {
		if !reached[block.Name] {
			v.report(block.Name, "No path leads here from the start of %s.", v.origin())
		}
	}

	for _, circle := range circles(findPaths(graph).ahead) {
		if !reached[circle[0]] {
			continue
		}

		v.report(circle[0], "%s lead back to each other, but a run can come in at more than one of them. "+
			"Let the way back lead to the one block that every path to the others passes.", list(circle))
	}

	limitless := keep(graph, func(c controllerapi.Connection) bool { return c.Limit == 0 })
	for _, circle := range circles(limitless) {
		v.report(circle[0], "%s can repeat for ever: set a limit on a connection between them.", list(circle))
	}
}

// circles groups the blocks that lead back to themselves with those they do it through.
func circles(definition controllerapi.Pipeline) [][]string {
	var groups [][]string

	grouped := make(map[string]bool)

	for _, block := range definition.Blocks {
		after := later(definition, block.Name)
		if grouped[block.Name] || !after[block.Name] {
			continue
		}

		var group []string

		for _, other := range definition.Blocks {
			if after[other.Name] && later(definition, other.Name)[block.Name] {
				grouped[other.Name] = true

				group = append(group, other.Name)
			}
		}

		groups = append(groups, group)
	}

	return groups
}

func list(names []string) string {
	last := len(names) - 1
	if last == 0 {
		return names[0]
	}

	return strings.Join(names[:last], ", ") + " and " + names[last]
}
