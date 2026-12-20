package main

import (
	"context"

	"connectrpc.com/connect/v2"
	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/sessionbuild"
)

// An unresolvable output directory disables launches without stopping the daemon.
func newProcessSupervisor(ctx context.Context) *processsupervisor.Supervisor {
	outputRoot, err := coagenthome.Join(coagenthome.ProcessesDirName)
	if err != nil {
		logger.Ctx(ctx).Named("main.process").Warn("process_output_dir", zap.Error(err))

		return processsupervisor.New("")
	}

	return processsupervisor.New(outputRoot)
}

// A shared tree connection keeps every protocol capability under the same token.
func agentProgram() environment.AgentProgram {
	return func(ctx context.Context, transport connect.Transport, token string) {
		input := sessionbuild.BuildInput{
			GitClient:  git.New(),
			Supervisor: newProcessSupervisor(ctx),
		}
		agent.New(agentclient.New(transport, token), input).Run(ctx)
	}
}
