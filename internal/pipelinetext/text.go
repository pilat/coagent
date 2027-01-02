package pipelinetext

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/pilat/coagent/internal/controllerapi"
)

const (
	// ListedRuns is how many runs one answer names.
	ListedRuns = 20
	// OutputBytes is how much of a block's output one answer holds; its end is kept.
	OutputBytes     = 12 * 1024
	shownExecutions = 40
	inputRunes      = 300
	reasonRunes     = 300
)

// Output is the end of what one execution of a block has written.
type Output struct {
	Execution controllerapi.BlockExecution
	Text      string
	Cut       bool
}

// PipelinesText lists a project's pipelines with what a run of each needs and when the server starts one.
func PipelinesText(pipelines []controllerapi.Pipeline) string {
	if len(pipelines) == 0 {
		return "This project has no pipelines yet. save_pipeline makes one."
	}

	var lines []string

	for _, definition := range pipelines {
		blocks := make([]string, 0, len(definition.Blocks))
		for _, block := range definition.Blocks {
			blocks = append(blocks, blockText(block))
		}

		lines = append(lines, fmt.Sprintf("%q\n  blocks: %s", definition.Name, strings.Join(blocks, ", ")))

		if len(definition.Inputs) > 0 {
			lines = append(lines, "  inputs: "+inputNames(definition.Inputs))
		}

		for _, wanted := range definition.Schedules {
			lines = append(lines, "  schedule: "+scheduleText(wanted))
		}

		if last := definition.LastRun; last != nil {
			lines = append(lines, fmt.Sprintf("  last run: #%d %s, started %s", last.ID, last.State,
				moment(last.StartedAt)))
		}
	}

	return strings.Join(lines, "\n")
}

// RunsText lists runs, newest first; more says that older ones were left out.
func RunsText(runs []controllerapi.Run, more bool) string {
	if len(runs) == 0 {
		return "No such runs."
	}

	lines := make([]string, 0, len(runs)+1)

	for _, item := range runs {
		line := runLine(item)
		if item.Title != "" {
			line += fmt.Sprintf(": %q", clip(item.Title, inputRunes))
		}

		lines = append(lines, line)
	}

	if more {
		lines = append(lines, "There are older ones; narrow the list with pipeline or state.")
	}

	return strings.Join(lines, "\n")
}

// RunText shows how a run stands: its inputs and what each of its blocks came to. Of a group it shows the blocks of
// one item: the given one, or the newest for 0.
func RunText(details controllerapi.RunDetails, item int) string {
	lines := []string{runLine(details.Run)}

	for _, name := range slices.Sorted(maps.Keys(details.Inputs)) {
		lines = append(lines, fmt.Sprintf("input %s: %q", name, clip(details.Inputs[name], inputRunes)))
	}

	executions, left := newest(details.Executions, 0, 0)
	lines = append(lines, left...)

	come := make(map[string]bool)
	for _, execution := range details.Executions {
		come[execution.Block] = true
	}

	for _, execution := range executions {
		lines = append(lines, "- "+executionLine(execution))

		if len(execution.Items) > 0 && !execution.Earlier {
			once := slices.ContainsFunc(details.Pipeline.Blocks, func(block controllerapi.Block) bool {
				return block.Name == execution.Block && block.Group != nil && block.Group.ForEach == nil
			})
			lines = append(lines, groupLines(details.Executions, execution, item, once)...)
		}
	}

	for _, block := range details.Pipeline.Blocks {
		if !come[block.Name] {
			lines = append(lines, fmt.Sprintf("- %s: the run has not come to it", block.Name))
		}
	}

	return strings.Join(lines, "\n")
}

// OutputText shows the output of one execution after what RunText says about it.
func OutputText(output Output) string {
	head := "Output of " + output.Execution.Block
	if output.Execution.Item != 0 {
		head += fmt.Sprintf(", item %d", output.Execution.Item)
	}

	head += fmt.Sprintf(", attempt %d", output.Execution.Attempt)
	if output.Text == "" {
		return head + ": nothing"
	}

	if output.Cut {
		head += ", only its end"
	}

	body := strings.ReplaceAll(output.Text, "\r", "\\r")

	return head + ":\n> " + strings.ReplaceAll(body, "\n", "\n> ")
}

func blockText(block controllerapi.Block) string {
	if block.Group == nil {
		return fmt.Sprintf("%s (%s)", block.Name, block.Kind)
	}

	inside := make([]string, 0, len(block.Group.Blocks))
	for _, entry := range block.Group.Blocks {
		inside = append(inside, blockText(entry))
	}

	text := fmt.Sprintf("%s (group of %s", block.Name, strings.Join(inside, ", "))
	if each := block.Group.ForEach; each != nil {
		text += ", for each of " + each.List
	}

	return text + ")"
}

func inputNames(inputs []controllerapi.PipelineInput) string {
	names := make([]string, 0, len(inputs))

	for _, input := range inputs {
		if input.Required {
			names = append(names, input.Name+" (required)")
		} else {
			names = append(names, input.Name)
		}
	}

	return strings.Join(names, ", ")
}

func scheduleText(wanted controllerapi.PipelineSchedule) string {
	text := wanted.Cron
	if wanted.TimeZone != "" {
		text += " " + wanted.TimeZone
	}

	switch {
	case wanted.Paused:
		text += ", paused"
	case wanted.NextAt != nil:
		text += ", next " + moment(*wanted.NextAt)
	}

	if wanted.Note != "" {
		text += ", " + wanted.Note
	}

	return text
}

func runLine(item controllerapi.Run) string {
	line := fmt.Sprintf("Run #%d of %q %s, started by %s at %s", item.ID, item.PipelineName, item.State,
		starter(item.StartedBy), moment(item.StartedAt))
	if item.EndedAt != nil {
		line += ", ended at " + moment(*item.EndedAt)
	}

	return line
}

func executionLine(execution controllerapi.BlockExecution) string {
	line := fmt.Sprintf("%s: %s", execution.Block, execution.State)
	if execution.ExitStatus != nil {
		line += fmt.Sprintf(", exit status %d", *execution.ExitStatus)
	}

	if execution.Attempt > 1 {
		line += fmt.Sprintf(", attempt %d", execution.Attempt)
	}

	if execution.SessionID != 0 {
		line += fmt.Sprintf(", session #%d", execution.SessionID)
	}

	if len(execution.Held) > 0 {
		line += ", led to " + strings.Join(execution.Held, " and ")
	}

	if execution.DeadEnd {
		line += ", nothing followed although something should have"
	}

	if execution.Reason != "" {
		line += fmt.Sprintf(": %q", clip(execution.Reason, reasonRunes))
	}

	return line
}

func starter(startedBy string) string {
	switch startedBy {
	case controllerapi.StartedByOperator:
		return "the user"
	case controllerapi.StartedByChat:
		return "this chat"
	case controllerapi.StartedBySchedule:
		return "its schedule"
	default:
		return startedBy
	}
}

func clip(text string, width int) string {
	runes := []rune(text)
	if len(runes) <= width {
		return text
	}

	return fmt.Sprintf("%s … (%d more characters)", string(runes[:width]), len(runes)-width)
}

// moment writes a time as the timestamps in the user's messages are written.
func moment(at time.Time) string {
	return at.Local().Format("2006-01-02 15:04 MST")
}
