package pipeline

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pilat/coagent/internal/controllerapi"
)

// ItemEnd is how the blocks of a group ended for one item, and what the block that speaks for it handed on.
type ItemEnd struct {
	// Number is the item's place in the list, from 1.
	Number int
	State  controllerapi.RunState
	Block  string
	Output Output
}

// itemResult is one element of the JSON array that a group hands on.
type itemResult struct {
	Item   json.RawMessage          `json:"item"`
	State  controllerapi.BlockState `json:"state"`
	Block  string                   `json:"block"`
	Output string                   `json:"output"`
	Errors string                   `json:"errors,omitempty"`
	// Cut means that the beginning of a text or the end of the item is missing.
	Cut bool `json:"cut,omitempty"`
}

// Outcome tells how a walk that has ended came out and which execution speaks for it: the one it failed or was
// stopped at, else the one that began last.
func Outcome(executions []Execution) (controllerapi.RunState, Execution) {
	at := position{now: make(map[string]Execution)}

	for _, execution := range executions {
		if execution.Counted == CountedNow {
			at.now[execution.Block] = execution
		}
	}

	state := at.runState()
	var spoken Execution

	for _, execution := range executions {
		if execution.Counted != CountedNow || execution.State == controllerapi.BlockSkipped {
			continue
		}

		if state == controllerapi.RunFailed && !execution.DeadEnd ||
			state == controllerapi.RunStopped && execution.State != controllerapi.BlockStopped {
			continue
		}

		spoken = execution
	}

	return state, spoken
}

// GroupOutput is what a group hands on when it ends: the output of its blocks, or with a list a JSON array with the
// result of each item that was carried out, shortening output and errors before shortening items.
func GroupOutput(
	group controllerapi.Block, items []json.RawMessage, ends []ItemEnd, maxBytes int,
) (Output, error) {
	if forEach(group) == nil {
		return onlyOutput(ends[0]), nil
	}

	output := Output{State: controllerapi.BlockDone}

	for _, end := range ends {
		state := blockState(end.State)
		if state == controllerapi.BlockStopped || output.State == controllerapi.BlockDone {
			output.State = state
		}
	}

	if output.State != controllerapi.BlockDone {
		output.Reason = endedItems(ends, len(items), output.State)
	}

	text, err := results(items, ends, maxBytes)
	output.Text = text

	return output, err
}

func onlyOutput(end ItemEnd) Output {
	output := end.Output
	output.State = blockState(end.State)
	output.ExitStatus = nil

	if output.State != controllerapi.BlockDone {
		output.Reason = string(output.State) + end.place()
	}

	return output
}

// place names the block at which an item ended, with the reason when there is one.
func (e ItemEnd) place() string {
	if e.Output.Reason == "" {
		return " at " + e.Block
	}

	return " at " + e.Block + ": " + e.Output.Reason
}

func blockState(state controllerapi.RunState) controllerapi.BlockState {
	switch state {
	case controllerapi.RunSucceeded:
		return controllerapi.BlockDone
	case controllerapi.RunStopped:
		return controllerapi.BlockStopped
	case controllerapi.RunFailed, controllerapi.RunRunning:
	}

	return controllerapi.BlockFailed
}

// endedItems names the items that ended in this state: "item 3 of 5 failed at Lint", "items 3 and 7 of 12 failed".
func endedItems(ends []ItemEnd, all int, state controllerapi.BlockState) string {
	var numbers []string
	var last ItemEnd

	for _, end := range ends {
		if blockState(end.State) == state {
			numbers = append(numbers, strconv.Itoa(end.Number))
			last = end
		}
	}

	if len(numbers) == 1 {
		return fmt.Sprintf("item %s of %d %s%s", numbers[0], all, state, last.place())
	}

	return fmt.Sprintf("items %s of %d %s", list(numbers), all, state)
}

func results(items []json.RawMessage, ends []ItemEnd, maxBytes int) (string, error) {
	itemRoom := 0
	for _, item := range items {
		itemRoom = max(itemRoom, len(item))
	}

	for textRoom := maxBytes; ; {
		array := make([]itemResult, 0, len(ends))

		for _, end := range ends {
			result, err := newItemResult(items[end.Number-1], end, textRoom, itemRoom)
			if err != nil {
				return "", err
			}

			array = append(array, result)
		}

		encoded, err := encode(array)
		if err != nil {
			return "", err
		}

		if len(encoded) <= maxBytes || textRoom == 0 && itemRoom == 0 {
			return string(encoded), nil
		}

		if textRoom > 0 {
			textRoom /= 2
		} else {
			itemRoom /= 2
		}
	}
}

func newItemResult(item json.RawMessage, end ItemEnd, textRoom, itemRoom int) (itemResult, error) {
	output, cut := ending(end.Output.Text, textRoom)
	result := itemResult{
		Item:   item,
		State:  blockState(end.State),
		Block:  end.Block,
		Output: output,
		Cut:    cut || end.Output.TextCut,
	}

	result.Errors, cut = ending(end.Output.errorText(), textRoom)
	result.Cut = result.Cut || cut || end.Output.ErrorsCut

	if len(item) <= itemRoom {
		return result, nil
	}

	text := ItemText(item)
	if len(text) <= itemRoom {
		return result, nil
	}

	shortened, err := encode(strings.ToValidUTF8(text[:itemRoom], ""))
	result.Item, result.Cut = shortened, true

	return result, err
}

// ending returns the last bytes of a text, whole characters only, and whether something is missing before them.
func ending(text string, room int) (string, bool) {
	start := max(0, len(text)-room)
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}

	return text[start:], start > 0
}
