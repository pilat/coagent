package daemon

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

// commandProgram stands in for the box that carries out command blocks.
type commandProgram func(ctx context.Context, command environment.Command, stdout, stderr io.Writer) (int, error)

func (e *harnessEnvironment) RunCommand(
	ctx context.Context, tree sessionwire.Tree, token string, command environment.Command, stdout, stderr io.Writer,
) (int, error) {
	e.connections.mu.Lock()
	e.connections.trees[token] = tree
	e.connections.mu.Unlock()

	if e.runCommand == nil {
		return 0, errors.New("the scenario runs no commands")
	}
	return e.runCommand(ctx, command, stdout, stderr)
}

// realProgram runs the block's program on the host with the block's environment.
func realProgram(ctx context.Context, command environment.Command, stdout, stderr io.Writer) (int, error) {
	program := exec.CommandContext(ctx, command.Program, command.Arguments()...)
	program.Env = []string{"PATH=" + os.Getenv("PATH")}
	for name, value := range command.Environment {
		program.Env = append(program.Env, name+"="+value)
	}
	program.Stdout = stdout
	program.Stderr = stderr
	err := program.Run()
	if exit, ended := errors.AsType[*exec.ExitError](err); ended && exit.Exited() {
		return exit.ExitCode(), nil
	}
	return 0, err
}

func bashBlock(name, script string) controllerapi.Block {
	return controllerapi.Block{Name: name, Kind: controllerapi.BlockKindBash, Script: script}
}

func (h *harness) blockOutput(executionID int64) string {
	h.t.Helper()
	output, err := h.mgr.pipelines.BlockOutput(h.ctx, executionID, logBytes)
	require.NoError(h.t, err)
	return string(output.Content)
}
