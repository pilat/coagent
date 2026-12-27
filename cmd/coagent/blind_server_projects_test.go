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

func blindProjects(existing, temporary string) []blindProject {
	return []blindProject{
		{directory: existing, id: 1},
		{directory: temporary, id: 2},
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

// The fake engine preserves the box marker after the client exits.
func (s *blindServer) requireAgentIsolation(t *testing.T) {
	t.Helper()
	f := s.fixture
	pid := f.agent(t)
	arguments := processArguments(pid)
	require.Len(t, arguments, 3)
	require.Equal(t, agentArgument, arguments[1])
	processAssertAgentEnvironment(t, f, pid)
}
