package pipeline

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
)

// Judge names the blocks that an execution's end leads to and whether it is a dead end: it failed with nothing to
// follow, or what should have followed has used up its limit. executions are those of the run that count.
func Judge(
	definition controllerapi.Pipeline,
	block string,
	state controllerapi.BlockState,
	executions []Execution,
	data Values,
) ([]string, bool) {
	held := []string{}
	usedUp := false
	back, nearest := start, 0
	routes := findPaths(definition)

	for _, connection := range definition.Connections {
		if connection.From != block || !matches(connection.On, state) || !data.passes(connection.Test) {
			continue
		}

		if connection.Limit > 0 && uses(connection, executions) >= connection.Limit {
			usedUp = true
			continue
		}

		if !slices.Contains(routes.back, connection) {
			held = append(held, connection.To)
			continue
		}

		// Only one way back can be taken, so only the nearest holds and is counted.
		if size := len(routes.round(connection.To)); nearest == 0 || size < nearest {
			nearest = size
			back = connection.To
		}
	}

	if back != start {
		held = append(held, back)
	}

	return held, len(held) == 0 && (usedUp || state == controllerapi.BlockFailed)
}

func uses(connection controllerapi.Connection, executions []Execution) int {
	count := 0

	for _, execution := range executions {
		if execution.Block == connection.From && slices.Contains(execution.Held, connection.To) {
			count++
		}
	}

	return count
}

func matches(outcome controllerapi.ConnectionOutcome, state controllerapi.BlockState) bool {
	switch state {
	case controllerapi.BlockDone:
		return outcome == "" || outcome == controllerapi.OnSuccess || outcome == controllerapi.OnAlways
	case controllerapi.BlockFailed:
		return outcome == controllerapi.OnFailure || outcome == controllerapi.OnAlways
	case controllerapi.BlockRunning, controllerapi.BlockStopped, controllerapi.BlockSkipped:
	}

	return false
}

func (v Values) passes(test *controllerapi.ConnectionTest) bool {
	if test == nil {
		return true
	}

	value := strings.TrimSpace(v.plain(test.Value))
	against := strings.TrimSpace(test.Against)

	switch test.Operator {
	case controllerapi.TestIs:
		return value == against
	case controllerapi.TestIsNot:
		return value != against
	case controllerapi.TestContains:
		return strings.Contains(value, against)
	case controllerapi.TestContainsNot:
		return !strings.Contains(value, against)
	case controllerapi.TestGreater, controllerapi.TestLess:
		return compareNumbers(test.Operator, value, against)
	default:
		return false
	}
}

func compareNumbers(operator controllerapi.TestOperator, value, against string) bool {
	left, leftOK := number(value)
	right, rightOK := number(against)

	if !leftOK || !rightOK {
		return false
	}

	if operator == controllerapi.TestGreater {
		return left > right
	}

	return left < right
}

func number(text string) (float64, bool) {
	value, err := strconv.ParseFloat(text, 64)

	return value, err == nil && !math.IsNaN(value) && !math.IsInf(value, 0)
}
