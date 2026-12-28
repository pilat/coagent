//go:build integration && linux

package main

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/procexec"
)

func TestAgentMode_NeedsItsToken(t *testing.T) {
	output, err := agentModeFailure(t, "")
	require.Error(t, err)
	require.Contains(t, output, "agent mode requires one tree token on stdin")
}

func TestAgentMode_NeedsTheServersAddress(t *testing.T) {
	image, err := procexec.OpenImage()
	require.NoError(t, err)
	defer image.Close()
	command := exec.Command(procexec.DescriptorPath(3), environment.AgentMode)
	command.ExtraFiles = []*os.File{image}
	command.Env = isolatedProcessEnv(os.Environ(), t.TempDir())
	output, err := command.CombinedOutput()
	require.Error(t, err)
	require.Contains(t, string(output), "agent mode requires the server's two sockets and the relay's address")
}

func TestAgentMode_RequiresAReachableSocket(t *testing.T) {
	token := strings.Repeat("x", 64)
	output, err := agentModeFailure(t, token)
	require.Error(t, err)
	require.Contains(t, output, "follow agent control stream")
	require.Equal(t, 1, strings.Count(output, "follow agent control stream"))
	require.Contains(t, output, "agent.sock")
	require.NotContains(t, output, token)
}

func TestAgentMode_RefusesAnOccupiedRelayPort(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	token := strings.Repeat("x", 64)
	output, err := agentModeFailureAt(t, token, listener.Addr().String())
	require.Error(t, err)
	require.Contains(t, output, "bind the box's way to the network")
	require.NotContains(t, output, "follow agent control stream")
	require.NotContains(t, output, token)
}

func agentModeFailure(t *testing.T, token string) (string, error) {
	t.Helper()
	return agentModeFailureAt(t, token, "127.0.0.1:0")
}

func agentModeFailureAt(t *testing.T, token, relay string) (string, error) {
	t.Helper()
	image, err := procexec.OpenImage()
	require.NoError(t, err)
	defer image.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	home := t.TempDir()
	cmd := exec.CommandContext(
		ctx,
		procexec.DescriptorPath(3),
		environment.AgentMode,
		filepath.Join(home, "agent.sock"),
		filepath.Join(home, "egress.sock"),
		relay,
	)
	cmd.ExtraFiles = []*os.File{image}
	cmd.Stdin = strings.NewReader(token)
	cmd.Env = isolatedProcessEnv(os.Environ(), home)
	output, err := cmd.CombinedOutput()
	require.NoError(t, ctx.Err())
	return string(output), err
}
