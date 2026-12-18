package builtin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func (t *bashTool) waitForegroundTerminal(
	ctx context.Context,
	process *processsupervisor.Process,
	command string,
) (*tool.Result, error) {
	result, done, err := t.waitForeground(ctx, process, process.Record().Deadline.Add(tool.InTurnWaitLimit), command)
	if done || err != nil {
		return result, err
	}

	return nil, t.abortCandidate(context.WithoutCancel(ctx), process, sessionwire.ProcessIntentDaemonShutdown,
		errors.New("foreground process did not terminalize after its deadline"))
}

func (t *bashTool) waitForeground(
	ctx context.Context,
	process *processsupervisor.Process,
	until time.Time,
	command string,
) (*tool.Result, bool, error) {
	record, done, err := process.Wait(ctx, until)
	if ctx.Err() != nil {
		return nil, false, t.abortCandidate(
			context.WithoutCancel(ctx),
			process,
			sessionwire.ProcessIntentSessionStopped,
			ctx.Err(),
		)
	}

	if err != nil {
		return nil, false, fmt.Errorf("wait for foreground process: %w", err)
	}

	if !done {
		return nil, false, nil
	}

	return t.foregroundResult(process, record, command), true, nil
}

func (t *bashTool) foregroundResult(
	process *processsupervisor.Process,
	record sessionwire.Process,
	command string,
) *tool.Result {
	title := bashTitle(command)

	//nolint:exhaustive // Only terminal states reach this switch.
	switch record.State {
	case sessionwire.ProcessStateCompleted:
		output, truncated := t.inlineOutput(process, record)

		return &tool.Result{
			Title:  title,
			Output: output,
			Metadata: map[string]any{
				metaKeyProcessID: record.ID,
				metaKeyExitCode:  *record.ExitCode,
				metaKeyTimedOut:  false,
				metaKeyTruncated: truncated,
			},
		}
	case sessionwire.ProcessStateFailed:
		output, truncated := t.inlineOutput(process, record)
		if hint := t.failureHint(output); hint != "" {
			output += "\n\n" + hint
		}

		return &tool.Result{
			Title:   title,
			Output:  output,
			IsError: true,
			Metadata: map[string]any{
				metaKeyExitCode:  *record.ExitCode,
				metaKeyTimedOut:  false,
				metaKeyTruncated: truncated,
			},
		}
	case sessionwire.ProcessStateTimedOut:
		output, truncated := t.inlineOutput(process, record)
		output += "\n\n(Command timed out after " + record.Deadline.Sub(record.CreatedAt).String() + ")"

		return &tool.Result{
			Title:   title,
			Output:  output,
			IsError: true,
			Metadata: map[string]any{
				metaKeyExitCode:  -1,
				metaKeyTimedOut:  true,
				metaKeyTruncated: truncated,
			},
		}
	case sessionwire.ProcessStateOutputLimitExceeded:
		return &tool.Result{
			Title: title,
			Output: "Output exceeded the 100 MiB capture cap; the process group was killed." +
				"\nFull output: " + record.OutputPath,
			IsError: true,
			Metadata: map[string]any{
				metaKeyProcessID: record.ID,
			},
		}
	case sessionwire.ProcessStateCancelled, sessionwire.ProcessStateInterrupted:
		output, truncated := t.retainedInlineOutput(record)

		return terminatedForegroundResult(title, record, output, truncated)
	default:
		output, truncated := t.inlineOutput(process, record)

		return terminatedForegroundResult(title, record, output, truncated)
	}
}

func terminatedForegroundResult(
	title string,
	record sessionwire.Process,
	output string,
	truncated bool,
) *tool.Result {
	return &tool.Result{
		Title:   title,
		Output:  output + "\n\n(command terminated: " + string(record.State) + ")",
		IsError: true,
		Metadata: map[string]any{
			metaKeyExitCode:  -1,
			metaKeyTimedOut:  false,
			metaKeyTruncated: truncated,
		},
	}
}

func (t *bashTool) retainedInlineOutput(record sessionwire.Process) (string, bool) {
	text, truncated, ok := processsupervisor.ExtractTail(record.OutputPath, 100000, maxOutputSize)
	if !ok {
		return "(text preview unavailable)\nOutput file: " + record.OutputPath, true
	}

	if strings.TrimSpace(text) == "" {
		text = noOutput
	} else {
		text = strings.TrimSuffix(text, "\n")
	}

	if truncated {
		text = "(output truncated at the inline limit)"
	}

	return text + "\nOutput file: " + record.OutputPath, truncated
}

func (t *bashTool) inlineOutput(process *processsupervisor.Process, record sessionwire.Process) (string, bool) {
	text, truncated, ok := processsupervisor.ExtractTail(record.OutputPath, 100000, maxOutputSize)
	if !ok {
		return "(text preview unavailable)\nOutput file: " + record.OutputPath, true
	}

	if truncated {
		return "(output truncated at the inline limit)\n" + t.spillNotice(record), true
	}

	if strings.TrimSpace(text) == "" {
		return t.consumeInlineCandidate(process, record, noOutput)
	}

	return t.consumeInlineCandidate(process, record, strings.TrimSuffix(text, "\n"))
}

func (t *bashTool) consumeInlineCandidate(
	process *processsupervisor.Process,
	record sessionwire.Process,
	text string,
) (string, bool) {
	if err := t.removeCandidate(process); err != nil {
		return text + retainedOutputNotice(record, err), false
	}

	return text, false
}

func (t *bashTool) removeCandidate(process *processsupervisor.Process) error {
	if err := t.process.RemoveOutput(process); err != nil {
		return fmt.Errorf("remove inline candidate: %w", err)
	}

	return nil
}

func retainedOutputNotice(record sessionwire.Process, err error) string {
	return "\n\nOutput file retained after cleanup failure: " + record.OutputPath + " (" + err.Error() + ")"
}

func (t *bashTool) spillNotice(record sessionwire.Process) string {
	return "Output exceeded the inline limit (" + fmt.Sprintf("%.1f", float64(record.OutputSize)/1024) +
		" KB); read a suffix of " + record.OutputPath + " with the tail tool"
}

func bashTitle(command string) string {
	if len(command) <= 50 {
		return command
	}

	return command[:50] + "..."
}

func (t *bashTool) failureHint(output string) string {
	if hint := sandboxHint(output, t.runner.WritableRoots(), t.workDir); hint != "" {
		return hint
	}

	return ""
}

func (t *bashTool) backgroundedResult(record sessionwire.Process, automatic bool) *tool.Result {
	status := "Background execution was requested, so the command is now running in the background."
	if automatic {
		status = "The command was still running after 10 seconds, so it was moved to the background and is still running."
	}

	return &tool.Result{
		Title: "background process started",
		Output: status +
			"\nBackground process ID (not an operating-system PID): " + record.ID +
			"\nOutput file: " + record.OutputPath +
			"\nIf this command is wrong, stuck, redundant, or no longer needed, stop it with cancel_process using this background process ID." +
			"\nThe final result will arrive automatically in a new turn; do not poll." +
			"\nDo not use sleep or another timer to poll; deliberate output inspection remains available." +
			"\nDo not launch an overlapping command for the same goal; continue only useful independent work." +
			"\nWhen none remains, briefly report what is still running and end the response.",
		Metadata: map[string]any{
			metaKeyProcessID: record.ID,
		},
	}
}
