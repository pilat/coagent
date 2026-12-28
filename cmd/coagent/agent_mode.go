package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionbuild"
)

func runAgent(args []string) (bool, error) {
	if len(args) == 0 || args[0] != environment.AgentMode {
		return false, nil
	}

	if len(args) != 4 {
		return true, errors.New("agent mode requires the server's two sockets and the relay's address")
	}

	if _, err := os.Stdout.WriteString(environment.AgentReady); err != nil {
		return true, fmt.Errorf("signal agent readiness: %w", err)
	}

	token, err := io.ReadAll(io.LimitReader(os.Stdin, 65))
	if err != nil {
		return true, fmt.Errorf("read agent token: %w", err)
	}

	if len(token) != 64 {
		return true, errors.New("agent mode requires one tree token on stdin")
	}

	// Catching signals keeps exec's default dispositions for the agent's commands.
	signals := make(chan os.Signal, 2)

	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(signals)

	logger.Init(logger.WithConsoleOutput(os.Stderr), logger.WithSessionPrefix())

	transport, closeTransport := agentclient.NewTransport(args[1])
	defer closeTransport()

	ctx := context.Background()

	relay, err := agentclient.NewRelay(ctx, args[3], args[2], string(token))
	if err != nil {
		return true, fmt.Errorf("start tree agent: %w", err)
	}

	defer func() { _ = relay.Close() }()

	go relay.Serve()

	err = agent.New(agentclient.New(transport, string(token)), sessionbuild.BuildInput{
		GitClient:  git.New(),
		Supervisor: newProcessSupervisor(ctx),
	}).Run(ctx)
	if err != nil {
		return true, fmt.Errorf("run tree agent: %w", err)
	}

	return true, nil
}
