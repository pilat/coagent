package sessionbuild

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionprompt"
)

func (in BuildInput) runningProcesses(ctx context.Context) (string, error) {
	if in.ProcessService == nil {
		return "", nil
	}

	processes, err := in.ProcessService.Running(ctx, in.Record.ID)
	if err != nil {
		return "", fmt.Errorf("list running processes: %w", err)
	}

	return backgroundprocess.RenderRunningAt(processes, time.Now()), nil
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
