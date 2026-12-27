//go:build integration && linux && amd64

package main

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
)

type blindProject struct {
	directory string
	id        int64
}

// A known folder is inserted again and ignored, which still takes an id: 3 is the temporary
// project's session, and 4 is the source repository looked up for the worktree.
func blindProjects(existing, temporary, worktree string) []blindProject {
	return []blindProject{
		{directory: existing, id: 1},
		{directory: temporary, id: 2},
		{directory: worktree, id: 5},
	}
}

func (s *blindServer) requireProjectID(t *testing.T, sessionID int64, directory string) {
	t.Helper()
	path := filepath.Join(s.fixture.home, coagenthome.DirName, coagenthome.DBFileName)
	database, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	require.NoError(t, err)
	defer database.Close()
	var actual blindProject
	err = database.QueryRowContext(t.Context(),
		`SELECT p.work_dir, p.id FROM sessions s JOIN projects p ON p.id = s.project_id WHERE s.id = ?`,
		sessionID).Scan(&actual.directory, &actual.id)
	require.NoError(t, err)
	require.Equal(t, directory, actual.directory)
	require.Contains(t, s.projects, actual, "the project got another id, so its process directory is not hidden")
}

// requireAgentIsolation looks at the server's own child, because inside a box the agent's arguments are the same.
func (s *blindServer) requireAgentIsolation(t *testing.T) {
	t.Helper()
	f := s.fixture
	pid := f.agent(t)
	for processParent(pid) != f.daemon.pid {
		pid = processParent(pid)
		require.Greater(t, pid, 1, "the agent does not descend from the server")
	}
	arguments := processArguments(pid)
	if !f.boxed {
		require.Equal(t, []string{"coagent", agentArgument}, arguments)
		return
	}
	require.NotEmpty(t, arguments)
	require.Equal(t, "bwrap", filepath.Base(arguments[0]))
	require.Equal(t, []string{"/dev/coagent", agentArgument}, arguments[len(arguments)-2:])
}
