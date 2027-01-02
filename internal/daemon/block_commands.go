package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/runstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

const commandLogInterval = 2 * time.Second

var blockPrograms = map[controllerapi.BlockKind]string{
	controllerapi.BlockKindBash:       "bash",
	controllerapi.BlockKindPython:     "python3",
	controllerapi.BlockKindJavaScript: "node",
}

// Commands that shutdown keeps from starting stay running in the ledger for the next server to settle.
func (s *Service) startCommands(ctx context.Context, progress runstore.Progress) {
	for _, command := range progress.Commands {
		if s.serviceEnding() {
			return
		}

		stopping, finish := s.registerCommand(ctx, command)

		if !s.life.Go("daemon.command", func(ctx context.Context) {
			defer finish()

			ctx, cancel := context.WithCancel(ctx)
			defer cancel()

			stop := context.AfterFunc(stopping, cancel)
			defer stop()

			s.runCommand(ctx, command)
		}) {
			finish()
		}
	}
}

func (s *Service) runCommand(ctx context.Context, command runstore.Command) {
	log := logger.Ctx(ctx).Named("daemon.command").With(zap.Int64("execution_id", command.ExecutionID))

	// A stop that came before the registration found nothing to cancel.
	runs, err := s.runs.ExecutionRuns(ctx, command.ExecutionID)
	if err != nil {
		if ctx.Err() == nil {
			log.Error("check_command_failed", zap.Error(err))
		}

		return
	}

	if !runs {
		return
	}

	end, interrupted := s.carryOut(ctx, command)
	if interrupted {
		return
	}

	if err := s.endBlock(context.WithoutCancel(ctx), command.ExecutionID, end); err != nil {
		log.Error("end_command_failed", zap.Error(err))
	}
}

// carryOut reports an interruption when a stop or a shutdown ended the program: the ledger already says so, or
// the next start will.
func (s *Service) carryOut(ctx context.Context, command runstore.Command) (pipeline.Output, bool) {
	token, err := newCommandToken()
	if err != nil {
		return failedCommand(err), s.serviceEnding() || ctx.Err() != nil
	}

	if err := s.freeReplacedFolder(ctx, command.ProjectID); err != nil {
		return failedCommand(err), s.serviceEnding() || ctx.Err() != nil
	}

	tree := s.treeFacts(command.ProjectID, command.WorkDir)
	tree.Image = command.Image
	tree.VirtualKeys = s.agents.egress.NewKeys()

	if s.serviceEnding() {
		return pipeline.Output{}, true
	}

	s.openCommandNetwork(token, tree.VirtualKeys, command)
	defer s.agents.egress.End(token)

	output := newCommandOutput()
	finishLog := s.keepLog(ctx, command.ExecutionID, output)

	status, err := s.environments.RunCommand(ctx, tree, token, environment.Command{
		Program:     blockPrograms[command.Kind],
		Script:      command.Script,
		Environment: command.Environment,
	}, output.stdout(), output.stderr())

	finishLog()

	if err != nil && (s.serviceEnding() || ctx.Err() != nil) {
		return pipeline.Output{}, true
	}

	end := pipeline.Output{State: controllerapi.BlockDone, ExitStatus: &status}
	if err != nil {
		end = failedCommand(err)
	} else if status != 0 {
		end.State = controllerapi.BlockFailed
	}

	data := output.handedOn()
	end.Text = data.Text
	end.TextCut = data.TextCut
	end.Errors = data.Errors
	end.ErrorsCut = data.ErrorsCut

	return end, false
}

func (s *Service) openCommandNetwork(token string, keys map[string]string, command runstore.Command) {
	s.agents.egress.Open(token, keys,
		zap.Int64("project_id", command.ProjectID),
		zap.Int64("run_id", command.RunID),
		zap.Int64("execution_id", command.ExecutionID),
	)
}

// freeReplacedFolder ends the project's idle agents that hold a box with a folder that was replaced since. A busy
// one keeps the box as it is, and the box then refuses the command.
func (s *Service) freeReplacedFolder(ctx context.Context, projectID int64) error {
	if !s.agents.projectStale(projectID) {
		return nil
	}

	_, err := s.endIdleAgents(ctx, s.agents.neighbours(&sessionwire.SessionRecord{ProjectID: projectID}))

	return err
}

func failedCommand(err error) pipeline.Output {
	return pipeline.Output{State: controllerapi.BlockFailed, Reason: err.Error()}
}

// newCommandToken makes what only the egress proxy learns: the agent socket never does, so a program has a
// network but no right to act as an agent.
func newCommandToken() (string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", fmt.Errorf("make the command's token: %w", err)
	}

	return hex.EncodeToString(secret), nil
}

// keepLog saves the output while it grows; the returned function saves the rest and ends that.
func (s *Service) keepLog(ctx context.Context, executionID int64, output *commandOutput) func() {
	ctx = context.WithoutCancel(ctx)
	ended := make(chan struct{})

	save := func() {
		log, written, changed := output.takeLog()
		if !changed {
			return
		}

		if err := s.runs.SaveLog(ctx, executionID, log, written); err != nil {
			logger.Ctx(ctx).Named("daemon.command").Warn("save_log_failed", zap.Error(err))
		}
	}

	var worker sync.WaitGroup

	worker.Go(func() {
		ticker := time.NewTicker(commandLogInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				save()
			case <-ended:
				save()
				return
			}
		}
	})

	return func() {
		close(ended)
		worker.Wait()
	}
}
