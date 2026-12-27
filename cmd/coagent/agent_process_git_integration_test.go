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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/sessionstore"
)

const oldWorktreesDirName = "worktrees"

const processWorktreeCommitCommand = "git add -- committed.txt && " +
	"git -c user.name=Test -c user.email=test@example.test -c commit.gpgsign=false " +
	"commit -m 'test: worktree commit' && printf 'worktree-commit-ok\\n'"

func processSeedRepository(t *testing.T, f *processFixture) string {
	t.Helper()
	remote := filepath.Join(f.base, "origin.git")
	processGit(t, f, f.base, "init", "--bare", "-q", "-b", "trunk", remote)
	processGit(t, f, f.base, "init", "-q", "-b", "trunk", f.project)

	readme := filepath.Join(f.project, "README.md")
	require.NoError(t, os.WriteFile(readme, []byte("source fixture\n"), 0o600))
	processGit(t, f, f.project, "add", "--", "README.md")
	processGit(t, f, f.project, "-c", "user.name=Test", "-c", "user.email=test@example.test",
		"-c", "commit.gpgsign=false", "commit", "-qm", "test: seed repository")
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

// Seed repo_root before startup so the first agent receives the existing repository grant.
func processSeedWorktree(t *testing.T, f *processFixture) (int64, string) {
	t.Helper()
	directory := filepath.Join(
		f.home,
		coagenthome.DirName,
		oldWorktreesDirName,
		"project-1a2b3c4d",
		"agent-change",
	)
	processGit(t, f, f.project, "worktree", "add", "-q", "-b", "agent-change", directory, "origin/trunk")

	db, err := migrate.OpenDB(t.Context(), filepath.Join(f.home, coagenthome.DirName, coagenthome.DBFileName))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	provider, err := migrate.NewProvider(db)
	require.NoError(t, err)
	_, err = provider.Up(t.Context())
	require.NoError(t, err)
	store := sessionstore.NewStore(db)
	project, err := store.GetOrCreateProject(t.Context(), directory)
	require.NoError(t, err)
	root, _, err := store.CreateRoot(t.Context(), sessionstore.RootCreate{
		ProjectID:  project,
		Name:       "agent-change",
		WorkDir:    directory,
		Model:      "vendor/kept",
		Attributes: map[string]any{"repo_root": f.project},
	})
	require.NoError(t, err)

	return root.ID, directory
}

func processWorktreeTurn(request processModelRequest) processModelReply {
	if _, ok := request.result("write-worktree"); !ok {
		return processCall("write-worktree", "write", map[string]any{
			"file_path": "committed.txt", "content": "worktree change\n",
		})
	}

	if _, ok := request.result("commit-worktree"); !ok {
		return processCall("commit-worktree", "bash", map[string]any{
			"command": processWorktreeCommitCommand, "timeout": 9000,
		})
	}

	return processModelReply{Text: "worktree-committed"}
}

func processAssertWorktreeCommit(t *testing.T, f *processFixture, id int64, directory, initial string) {
	t.Helper()
	response, err := f.sessions.GetToolCall(t.Context(), &coagentv1.GetToolCallRequest{
		SessionId:  id,
		ToolCallId: "commit-worktree",
		MaxBytes:   8192,
	})
	require.NoError(t, err)
	assert.Equal(t, coagentv1.ToolCallState_TOOL_CALL_STATE_COMPLETED, response.GetToolCall().GetState())
	require.Contains(t, response.GetResult(), "worktree-commit-ok", "Git commit failed: %s", response.GetResult())
	assert.Equal(t, "agent-change", processGit(t, f, directory, "branch", "--show-current"))

	head := processGit(t, f, directory, "rev-parse", "HEAD")
	assert.NotEqual(t, initial, head)
	assert.Equal(t, head, processGit(t, f, f.project, "rev-parse", "refs/heads/agent-change"))
	assert.Equal(t, initial, processGit(t, f, directory, "rev-parse", "HEAD^"))
	assert.Equal(t, "test: worktree commit", processGit(t, f, directory, "log", "-1", "--format=%s"))
	assert.Equal(t, "worktree change", processGit(t, f, directory, "show", "HEAD:committed.txt"))
	assert.Empty(t, processGit(t, f, directory, "status", "--porcelain=v1"))
	assert.Contains(t, processGit(t, f, f.project, "worktree", "list", "--porcelain"), "worktree "+directory+"\n")
}

func processAssertSourceUnchanged(t *testing.T, f *processFixture, initial string) {
	t.Helper()
	assert.Equal(t, "trunk", processGit(t, f, f.project, "branch", "--show-current"))
	assert.Equal(t, initial, processGit(t, f, f.project, "rev-parse", "HEAD"))
	assert.Equal(t, "M README.md\n?? untracked.txt", processGit(t, f, f.project, "status", "--porcelain=v1"))

	readme, err := os.ReadFile(filepath.Join(f.project, "README.md"))
	require.NoError(t, err)
	assert.Equal(t, "source edit\n", string(readme))

	untracked, err := os.ReadFile(filepath.Join(f.project, "untracked.txt"))
	require.NoError(t, err)
	assert.Equal(t, "keep me\n", string(untracked))
	assert.NoFileExists(t, filepath.Join(f.project, "committed.txt"))
}
