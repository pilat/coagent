package pipelinetext

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
)

// newest returns the last executions of one place, the pipeline itself or an item of a group, and a line about
// those it leaves out.
func newest(all []controllerapi.BlockExecution, groupID int64, item int) ([]controllerapi.BlockExecution, []string) {
	here := slices.DeleteFunc(slices.Clone(all), func(execution controllerapi.BlockExecution) bool {
		return execution.GroupID != groupID || execution.Item != item
	})

	left := len(here) - shownExecutions
	if left <= 0 {
		return here, nil
	}

	return here[left:], []string{fmt.Sprintf("(%d earlier executions of blocks are left out)", left)}
}

// groupLines sums up the items of a group and shows the blocks of one of them: the given one, or for 0 that of the
// newest execution.
func groupLines(all []controllerapi.BlockExecution, group controllerapi.BlockExecution, item int, once bool) []string {
	states := make(map[int]controllerapi.BlockState)
	last := 0

	for _, execution := range all {
		if execution.GroupID == group.ID && !execution.Earlier {
			states[execution.Item] = itemState(states[execution.Item], execution)
			last = execution.Item
		}
	}

	if item < 1 || item > len(group.Items) {
		item = last
	}

	if item == 0 {
		return nil
	}

	lines := []string{
		"  " + itemsText(states, len(group.Items)),
		fmt.Sprintf("  item %d %q:", item, group.Items[item-1]),
	}
	if once {
		lines = []string{"  runs once:"}
		if group.State.Ended() {
			lines[0] = "  ran once:"
		}
	}

	executions, left := newest(all, group.ID, item)
	for _, line := range left {
		lines = append(lines, "  "+line)
	}

	for _, execution := range executions {
		lines = append(lines, "  - "+executionLine(execution))
	}

	return lines
}

// itemState adds one more execution to what is known of its item.
func itemState(state controllerapi.BlockState, execution controllerapi.BlockExecution) controllerapi.BlockState {
	switch {
	case state == controllerapi.BlockRunning || !execution.State.Ended():
		return controllerapi.BlockRunning
	case execution.State == controllerapi.BlockStopped:
		return execution.State
	case state != "" && state != controllerapi.BlockDone:
		return state
	case execution.DeadEnd:
		return controllerapi.BlockFailed
	default:
		return controllerapi.BlockDone
	}
}

// itemsText is such as "5 items: 2 done, running: 3, not started: 2 more".
func itemsText(states map[int]controllerapi.BlockState, all int) string {
	numbers := make(map[controllerapi.BlockState][]string)
	for _, item := range slices.Sorted(maps.Keys(states)) {
		numbers[states[item]] = append(numbers[states[item]], strconv.Itoa(item))
	}

	parts := []string{fmt.Sprintf("%d items: %d done", all, len(numbers[controllerapi.BlockDone]))}

	for _, state := range []controllerapi.BlockState{
		controllerapi.BlockFailed, controllerapi.BlockStopped, controllerapi.BlockRunning,
	} {
		if len(numbers[state]) > 0 {
			parts = append(parts, fmt.Sprintf("%s: %s", state, strings.Join(numbers[state], ", ")))
		}
	}

	if waiting := all - len(states); waiting > 0 {
		parts = append(parts, fmt.Sprintf("not started: %d more", waiting))
	}

	return strings.Join(parts, ", ")
}
