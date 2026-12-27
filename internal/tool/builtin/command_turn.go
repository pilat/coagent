package builtin

import (
	"context"
	"errors"

	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func requireCommandTurn(ctx context.Context, command string) error {
	if tool.CommandOpen(ctx, command) {
		return nil
	}

	return errors.New(sessionwire.CommandTurnRefusalText(command))
}
