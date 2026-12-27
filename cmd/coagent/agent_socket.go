package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/daemon"
	"github.com/pilat/coagent/internal/localapi"
	"github.com/pilat/coagent/internal/logger"
)

func startAgentSocket(ctx context.Context, service *daemon.Service) error {
	path, err := coagenthome.Join(coagenthome.RuntimeDirName, coagenthome.AgentSocketFileName)
	if err != nil {
		return fmt.Errorf("resolve agent socket: %w", err)
	}

	listener, err := localapi.ListenUnix(ctx, path)
	if err != nil {
		return fmt.Errorf("bind agent socket: %w", err)
	}

	log := logger.Ctx(ctx).Named("main.agent")

	go func() {
		defer func() {
			if value := recover(); value != nil {
				log.Error("agent_socket_panic", zap.Any("panic", value), zap.Stack("stack"))
			}
		}()

		if err := service.ServeAgents(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("serve_agents", zap.Error(err))
		}
	}()

	return nil
}
