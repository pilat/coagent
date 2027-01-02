package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/boxssh"
)

func TestSSHMode_DispatchesAndReportsTheRefusal(t *testing.T) {
	requests := make(chan string, 1)
	const refusal = "the name is not allowed"
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.Method + " " + r.URL.String()
		http.Error(w, refusal, http.StatusForbidden)
	}))
	defer relay.Close()

	output, err := runSSHProcess(t, relay.URL, "nas", "2222")
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	assert.Positive(t, exit.ExitCode())
	assert.Contains(t, string(output), refusal)
	select {
	case request := <-requests:
		assert.Equal(t, "GET ssh://nas:2222", request)
	default:
		t.Error("the binary did not request an SSH connection")
	}
}

func TestSSHMode_RejectsTheWrongNumberOfArguments(t *testing.T) {
	output, err := runSSHProcess(t, "http://127.0.0.1", "nas")
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	assert.Positive(t, exit.ExitCode())
	assert.Contains(t, string(output), "ssh mode requires the proxy's address, a name and a port")
}

func runSSHProcess(t *testing.T, args ...string) ([]byte, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	executable, err := os.Executable()
	require.NoError(t, err)
	command := exec.CommandContext(ctx, executable, append([]string{boxssh.ConnectMode}, args...)...)
	command.Env = isolatedProcessEnv(os.Environ(), t.TempDir())

	return command.CombinedOutput()
}
