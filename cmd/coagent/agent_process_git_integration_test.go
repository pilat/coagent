//go:build integration && linux

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func processSeedRepository(t *testing.T, f *processFixture) string {
	t.Helper()
	remote := filepath.Join(f.base, "origin.git")
	processGit(t, f, f.base, "init", "--bare", "-q", "-b", "trunk", remote)
	processGit(t, f, f.base, "init", "-q", "-b", "trunk", f.project)

	readme := filepath.Join(f.project, "README.md")
	require.NoError(t, os.WriteFile(readme, []byte("source fixture\n"), 0o600))
	processGit(t, f, f.project, "-c", "user.name=Test", "-c", "user.email=test@example.test",
		"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "test: seed repository")
	processGit(t, f, f.project, "remote", "add", "origin", remote)
	processGit(t, f, f.project, "push", "-qu", "origin", "trunk")
	processGit(t, f, f.project, "remote", "set-head", "origin", "--auto")

	initial := processGit(t, f, f.project, "rev-parse", "HEAD")
	require.NoError(t, os.WriteFile(readme, []byte("source edit\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(f.project, "untracked.txt"), []byte("keep me\n"), 0o600))

	return initial
}

func processGit(t *testing.T, f *processFixture, directory string, arguments ...string) string {
	t.Helper()
	require.True(t, directory == f.base || strings.HasPrefix(directory, f.base+string(filepath.Separator)),
		"fixture Git directory is outside its temporary home")
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "git", arguments...)
	command.Dir = directory
	command.Env = isolatedProcessEnv(os.Environ(), f.home)
	output, err := command.CombinedOutput()
	require.NoError(t, err, "fixture Git %q in %q: %s", arguments, directory, output)

	return strings.TrimSpace(string(output))
}
