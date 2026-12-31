package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/shellenv"
)

// commandOutputGrace bounds the wait for children that keep the command's output open.
const commandOutputGrace = 5 * time.Second

func runCommand(args []string) (bool, error) {
	if len(args) == 0 || args[0] != environment.CommandMode {
		return false, nil
	}

	if len(args) != 3 {
		return true, errors.New("command mode requires the egress socket and the relay's address")
	}

	if _, err := os.Stdout.WriteString(environment.AgentReady); err != nil {
		return true, fmt.Errorf("signal command readiness: %w", err)
	}

	input, err := environment.ReadCommandInput(os.Stdin)
	if err != nil {
		return true, fmt.Errorf("read command input: %w", err)
	}

	// Standard error is the command's own.
	logger.Init(logger.WithConsoleOutput(io.Discard))

	ctx := context.Background()

	relay, err := agentclient.NewRelay(ctx, args[2], args[1], input.Token)
	if err != nil {
		return true, fmt.Errorf("start command: %w", err)
	}

	defer func() { _ = relay.Close() }()

	go relay.Serve()

	status, err := execute(ctx, input)
	if err != nil {
		return true, err
	}

	if _, err := fmt.Fprintf(os.Stdout, "%s%0*d", input.Ending, environment.CommandStatusDigits, status); err != nil {
		return true, fmt.Errorf("signal the command's end: %w", err)
	}

	return true, nil
}

func execute(ctx context.Context, input environment.CommandInput) (int, error) {
	shell := shellenv.New()

	defer func() { _ = shell.Close() }()

	cmd, err := prepareCommand(ctx, shell, input)
	if err != nil {
		return 0, err
	}

	// Values this long do not fit into the shell line that WrapExec builds from its own variables.
	cmd.Env = cmd.Environ()
	for name, value := range input.Environment {
		cmd.Env = append(cmd.Env, name+"="+value)
	}

	// Pipes instead of this process's own streams, so that no child left behind holds the server's call open.
	cmd.Stdout = struct{ io.Writer }{os.Stdout}
	cmd.Stderr = struct{ io.Writer }{os.Stderr}
	cmd.WaitDelay = commandOutputGrace
	// A script's own `kill 0` must not reach this process.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("start %s: %w", input.Program, err)
	}

	if err := cmd.Wait(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		if _, ok := errors.AsType[*exec.ExitError](err); !ok {
			return 0, fmt.Errorf("wait for %s: %w", input.Program, err)
		}
	}

	return commandStatus(cmd.ProcessState), nil
}

// prepareCommand gives a bash script the functions and aliases that an agent's bash commands have.
func prepareCommand(ctx context.Context, shell shellenv.Provider, input environment.CommandInput) (*exec.Cmd, error) {
	if input.Program == "bash" {
		return shell.ShellCommand(ctx, input.Script, input.WorkDir), nil
	}

	program, err := shell.LookPath(ctx, input.WorkDir, []string{input.Program})
	if err != nil {
		return nil, fmt.Errorf("find %s in the project's box: %w", input.Program, err)
	}

	cmd, err := shell.WrapExec(ctx, input.WorkDir, append([]string{program}, input.Arguments()...), nil)
	if err != nil {
		return nil, fmt.Errorf("prepare %s: %w", input.Program, err)
	}

	return cmd, nil
}

// commandStatus reports a signal as a shell does.
func commandStatus(state *os.ProcessState) int {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}

	return state.ExitCode()
}
