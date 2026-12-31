package environment

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"

	"github.com/pilat/coagent/internal/sessionwire"
)

// RunCommand enters and leaves the box as an agent does.
func (s *svc) RunCommand(
	ctx context.Context,
	tree sessionwire.Tree,
	token string,
	command Command,
	stdout, stderr io.Writer,
) (int, error) {
	// A running box keeps a removed folder mounted.
	if err := checkFolder(tree.WorkDir); err != nil {
		return -1, err
	}

	output := &commandOutput{next: stdout, ending: AgentReady + rand.Text()}

	input, err := (CommandInput{
		Command: command,
		Token:   token,
		WorkDir: tree.WorkDir,
		Ending:  output.ending,
	}).encode()
	if err != nil {
		return -1, err
	}

	b, err := s.projectBox(BoxRef{ProjectID: tree.ProjectID, WorkDir: tree.WorkDir, Image: tree.Image})
	if err != nil {
		return -1, err
	}

	entryCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	entry := &boxEntry{
		box:     b,
		kind:    "command",
		mode:    CommandMode,
		mark:    rand.Text(),
		keys:    tree.VirtualKeys,
		input:   input,
		stdout:  output,
		stderr:  &commandErrors{next: stderr},
		started: make(chan struct{}),
		cancel:  cancel,
	}

	return commandResult(ctx, output, entry.visit(entryCtx))
}

// commandResult believes a status only together with the ending, because Docker's client has statuses of its own.
func commandResult(ctx context.Context, output *commandOutput, err error) (int, error) {
	if output.ended() {
		return output.status(), nil
	}

	if ctx.Err() != nil {
		err = fmt.Errorf("run command: %w", ctx.Err())
	} else if err == nil {
		err = errors.New("docker left the command before it ended")
	}

	return -1, errors.Join(err, output.flush())
}
