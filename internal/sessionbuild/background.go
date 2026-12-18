package sessionbuild

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/sessionprompt"
)

func (in BuildInput) runningProcesses(ctx context.Context) (string, error) {
	processes := in.processes()
	if processes == nil {
		return "", nil
	}

	running, err := processes.Running(ctx)
	if err != nil {
		return "", fmt.Errorf("list running processes: %w", err)
	}

	return processsupervisor.RenderRunningAt(running, time.Now()), nil
}

func (in BuildInput) backgroundSnapshot(ctx context.Context) string {
	processes, err := in.runningProcesses(ctx)
	if err != nil {
		logger.Ctx(ctx).Named("sessionbuild.background").Warn(
			"list_running_processes", zap.Int64("session_id", in.Record.ID), zap.Error(err),
		)
	}

	return sessionprompt.BuildActiveBackgroundSection(processes, in.ActiveSubagents)
}

func (in BuildInput) processes() *processsupervisor.Processes {
	if in.Supervisor == nil {
		return nil
	}

	return in.Supervisor.Session(in.ProcessLedger, in.Record.ProjectID, in.Record.ID)
}
