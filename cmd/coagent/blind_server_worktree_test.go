//go:build integration && linux && amd64

package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
)

func (s *blindServer) worktreeTurn(t *testing.T) {
	t.Helper()
	defer s.check(t, "commit in an old worktree")
	f := s.fixture
	f.provider.set(processWorktreeTurn)
	id, directory := s.oldRoot, s.worktree
	s.requireProjectID(t, id, directory)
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
