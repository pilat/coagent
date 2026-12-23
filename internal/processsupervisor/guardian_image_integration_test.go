//go:build integration && linux

package processsupervisor

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGuardian_RunsTheOpenImage(t *testing.T) {
	home := t.TempDir()
	image := filepath.Join(home, "guardian-image")
	copyGuardianImage(t, image)

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	command := exec.CommandContext(ctx, image, "-test.run=^TestGuardianOpenImageHelper$", "-test.v")
	command.Dir = home
	command.Env = append(isolatedGuardianEnv(os.Environ(), home), "COAGENT_TEST_GUARDIAN_IMAGE=1")
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
	assert.NoFileExists(t, filepath.Join(home, "replacement-ran"), "guardian ran the replacement image")
}

func TestGuardianOpenImageHelper(t *testing.T) {
	if os.Getenv("COAGENT_TEST_GUARDIAN_IMAGE") != "1" {
		return
	}

	home := filepath.Dir(os.Args[0])
	marker := filepath.Join(home, "replacement-ran")
	replacement := filepath.Join(home, "replacement")
	script := "#!/bin/sh\nprintf wrong-image > " + strconv.Quote(marker) + "\nprintf 'READY\\n' >&3\n"
	require.NoError(t, os.WriteFile(replacement, []byte(script), 0o700))
	require.NoError(t, os.Rename(replacement, os.Args[0]))

	guardian, lease, err := New(home).startGuardian(t.Context(), filepath.Join(home, "output"))
	require.NoError(t, err)
	require.NoError(t, lease.Close())
	_ = guardian.Wait()
}

func copyGuardianImage(t *testing.T, path string) {
	t.Helper()

	source, err := os.Open("/proc/self/exe")
	require.NoError(t, err)
	defer source.Close()

	require.NoError(t, os.WriteFile(path, nil, 0o700))

	target, err := os.OpenFile(path, os.O_WRONLY, 0)
	require.NoError(t, err)

	written, err := io.Copy(target, source)
	require.NoError(t, err)
	require.NoError(t, target.Close())

	info, err := source.Stat()
	require.NoError(t, err)
	require.Equal(t, info.Size(), written)
}
