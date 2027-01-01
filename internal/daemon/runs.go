package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipelinestore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// StartRun launches a pipeline on behalf of startedBy. A repeated key answers with the first run.
func (s *Service) StartRun(ctx context.Context, start controllerapi.RunStart, startedBy string) (int64, error) {
	if s.serviceEnding() {
		return 0, errDaemonShuttingDown
	}

	progress, err := s.pipelines.StartRun(ctx, pipelinestore.Launch{
		PipelineID: start.PipelineID, Inputs: start.Inputs, StartedBy: startedBy, Key: start.IdempotencyKey,
	})
	if err != nil {
		return 0, fmt.Errorf("launch pipeline %d: %w", start.PipelineID, err)
	}

	s.startCommands(ctx, progress)

	return progress.RunID, nil
}

// RunAgain carries out one block of an ended run and everything after it anew.
func (s *Service) RunAgain(ctx context.Context, runID int64, block string) error {
	if err := s.waitCommands(ctx, runID); err != nil {
		return err
	}

	progress, err := s.pipelines.RunAgain(ctx, runID, block)
	if err != nil {
		return fmt.Errorf("carry out block %q of run %d: %w", block, runID, err)
	}

	s.startCommands(ctx, progress)

	return nil
}

// StopRun settles the run first, so that nothing more starts, and then ends what still works.
// Its sessions are stopped as /stop does, in the name of app when that is set.
func (s *Service) StopRun(ctx context.Context, runID int64, app string) error {
	stopped, err := s.pipelines.StopRun(ctx, runID)
	if err != nil {
		return fmt.Errorf("settle run %d: %w", runID, err)
	}

	s.cancelCommands(stopped.Executions)

	var failed error
	for _, id := range stopped.Sessions {
		failed = errors.Join(failed, s.stopBlockSession(context.WithoutCancel(ctx), id, app))
	}

	return errors.Join(failed, s.waitCommands(ctx, runID))
}

func (s *Service) stopBlockSession(ctx context.Context, sessionID int64, app string) error {
	record, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("load the session of a stopped block: %w", err)
	}

	if record.KilledAt != nil || record.Status == sessionwire.SessionStatusStopping ||
		record.Status == sessionwire.SessionStatusTerminating {
		return nil
	}

	host := orchestratorHost{s: s}

	state, err := host.sessionState(ctx, record)
	if err != nil {
		return err
	}

	needed, err := host.stopNeeded(ctx, sessionID, state)
	if err != nil || !needed {
		return err
	}

	if app != "" {
		return host.command(ctx, delegate{app: app}, sessionID, stopCommand)
	}

	return s.sendInput(ctx, sessionID, stopCommand, "", nil)
}
