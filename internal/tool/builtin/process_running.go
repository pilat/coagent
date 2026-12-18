package builtin

import (
	"context"
	"fmt"
	"slices"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func runningProcesses(
	ctx context.Context,
	service *processsupervisor.Processes,
) ([]sessionwire.Process, bool) {
	if service == nil {
		return nil, false
	}

	processes, err := service.Running(ctx)
	if err != nil {
		logger.Ctx(ctx).Named("tool.process").Warn("list_running_processes", zap.Error(err))

		return nil, false
	}

	return processes, true
}

func runningError(ctx context.Context, service *processsupervisor.Processes, cause error) error {
	processes, ok := runningProcesses(ctx, service)
	if !ok {
		return cause
	}

	ending := "this agent has no running background processes"
	if len(processes) > 0 {
		ending = "this agent's running background processes:\n" + processsupervisor.RenderRunning(processes)
	}

	return fmt.Errorf("%w; %s", cause, ending)
}

func (t *bashTool) startedResult(ctx context.Context, record sessionwire.Process, automatic bool) *tool.Result {
	result := t.backgroundedResult(record, automatic)
	processes, _ := runningProcesses(ctx, t.process)

	processes = slices.DeleteFunc(processes, func(p sessionwire.Process) bool { return p.ID == record.ID })
	if len(processes) == 0 {
		return result
	}

	list := processsupervisor.RenderRunningAt(processes, time.Now())
	result.Output += "\nOther background processes of this agent are still running; if this command repeats one of them, cancel one:\n" + list

	return result
}

func (t *bashTool) slotLimitError(ctx context.Context, cause error) error {
	err := fmt.Errorf(
		"start process: %w; do not retry with another command. "+
			"Cancel a wrong, stuck, or redundant existing process with cancel_process and its bgp_... ID. "+
			"Do not use sleep or another timer to poll existing processes. "+
			"Continue only useful independent work. "+
			"When none remains, briefly report what is still running and end the response",
		cause,
	)

	return runningError(ctx, t.process, err)
}
