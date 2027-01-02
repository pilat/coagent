package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/boxssh"
)

func runSSH(args []string) (bool, error) {
	if len(args) == 0 || args[0] != boxssh.ConnectMode {
		return false, nil
	}

	if len(args) != 4 {
		return true, errors.New("ssh mode requires the proxy's address, a name and a port")
	}

	if err := agentclient.CarrySSH(context.Background(), args[1], args[2], args[3], os.Stdin, os.Stdout); err != nil {
		return true, fmt.Errorf("open ssh: %w", err)
	}

	return true, nil
}
