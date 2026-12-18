package main

import (
	"context"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/coagenthome"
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
func connectAgent(server *agentserver.Server, token string) sessionbuild.Agent {
	return agentclient.New(server.Transport(), token)
}
