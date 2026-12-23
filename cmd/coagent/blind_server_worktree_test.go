//go:build integration && linux && amd64

package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
)

func (s *blindServer) worktreeTurn(t *testing.T) {
	t.Helper()
	defer s.check(t, "worktree creation and commit")
	f := s.fixture
	filter := s.filters[len(s.filters)-1]
	filter.mu.Lock()
	filter.creationPaths = []string{f.project, s.worktree}
	filter.creation = blindCreationCommands(f.project, s.worktree)
	filter.mu.Unlock()
	f.provider.set(processWorktreeTurn)
	id, directory := processCreateWorktree(t, f)
	require.Equal(t, s.worktree, directory)
	s.requireProjectID(t, id, directory)
	filter.mu.Lock()
	remaining := len(filter.creation)
	filter.mu.Unlock()
	require.Zero(t, remaining, "not all ten creation commands ran")
	f.send(t, id, "e2e:worktree")
	f.await(t, id, "worktree-committed")
	f.idle(t, id)
	result, err := f.sessions.GetToolCall(t.Context(), &coagentv1.GetToolCallRequest{
		SessionId:  id,
		ToolCallId: "commit-worktree",
		MaxBytes:   8192,
	})
	require.NoError(t, err)
	require.Contains(t, result.GetResult(), "worktree-commit-ok")
	require.Equal(t, "agent-change", processGit(t, f, directory, "branch", "--show-current"))
	require.Equal(t, "test: worktree commit", processGit(t, f, directory, "log", "-1", "--format=%s"))
	require.Equal(t, "worktree change", processGit(t, f, directory, "show", "HEAD:committed.txt"))
	s.status(t, id, "agent-change")
}

func blindCreationCommands(project, directory string) [][]string {
	return [][]string{
		{"git", "check-ref-format", "refs/heads/agent-change"},
		{"git", "-C", project, "rev-parse", "--path-format=absolute", "--git-common-dir"},
		{"git", "-C", project, "rev-parse", "--is-bare-repository"},
		{"git", "-C", project, "remote"},
		{"git", "-C", project, "ls-remote", "--symref", "origin", "HEAD"},
		{"git", "check-ref-format", "refs/heads/trunk"},
		{"git", "-C", project, "rev-parse", "--verify", "--quiet", "refs/heads/agent-change"},
		{"git", "-C", project, "fetch", "origin", "+refs/heads/trunk:refs/remotes/origin/trunk"},
		{"git", "-C", project, "branch", "--no-track", "agent-change", "refs/remotes/origin/trunk"},
		{"git", "-C", project, "worktree", "add", directory, "agent-change"},
	}
}
