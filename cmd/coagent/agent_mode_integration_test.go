//go:build integration && linux

package main

import (
	"context"
	"os"
	"os/exec"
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

func TestAgentMode_RequiresAReachableSocket(t *testing.T) {
	token := strings.Repeat("x", 64)
	output, err := agentModeFailure(t, token)
	require.Error(t, err)
	require.Contains(t, output, "follow agent control stream")
	require.Equal(t, 1, strings.Count(output, "follow agent control stream"))
	require.Contains(t, output, "agent.sock")
	require.NotContains(t, output, token)
}

func agentModeFailure(t *testing.T, token string) (string, error) {
	t.Helper()
	image, err := procexec.OpenImage()
	require.NoError(t, err)
	defer image.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, procexec.DescriptorPath(3), environment.AgentMode)
	cmd.ExtraFiles = []*os.File{image}
	cmd.Stdin = strings.NewReader(token)
	cmd.Env = isolatedProcessEnv(os.Environ(), t.TempDir())
	output, err := cmd.CombinedOutput()
	require.NoError(t, ctx.Err())
	return string(output), err
}
