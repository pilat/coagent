//go:build integration && linux && amd64

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/worktree"
)

type blindServer struct {
	fixture   *processFixture
	filters   []*blindfold
	projects  []blindProject
	worktree  string
	temporary string
}

func TestHarnessE2E_ABlindServerServesItsProjects(t *testing.T) {
	for _, mode := range []string{"plain", "boxed"} {
		t.Run(mode, func(t *testing.T) {
			s := newBlindServer(t, mode == "boxed")
			s.serveProject(t)
		})
	}
}

func newBlindServer(t *testing.T, boxed bool) *blindServer {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	s := &blindServer{}
	t.Cleanup(func() {
		for _, filter := range s.filters {
			require.NoError(t, filter.close())
		}
	})
	f := newProcessFixture(t, boxed, processFixtureOptions{
		emptyOperatorRules: true,
		startDaemon:        s.launch,
	})
	s.fixture = f
	s.worktree = worktree.WorktreePath(filepath.Join(f.home, ".coagent", "worktrees"), f.project, "agent-change")
	s.temporary = filepath.Join(f.home, ".coagent", "projects", ".temporary", "scratch")
	s.projects = blindProjects(f.project, s.temporary, s.worktree)
	processSeedRepository(t, f)
	for _, directory := range []string{f.project, filepath.Join(f.base, "origin.git")} {
		processGit(t, f, directory, "config", "maintenance.auto", "false")
		processGit(t, f, directory, "config", "gc.auto", "0")
	}
	blindProjectFiles(t, f.project)
	defer s.check(t, "first start")
	f.start(t)
	return s
}

func (s *blindServer) launch(t *testing.T, command *exec.Cmd) {
	t.Helper()
	f := s.fixture
	launcher, err := os.Executable()
	require.NoError(t, err)
	argv := append([]string(nil), command.Args...)
	command.Path = launcher
	names := []string{filepath.Join(f.project, ".git")}
	var projects []string
	for _, project := range s.projects {
		processes, err := coagenthome.ProcessProjectDirName(project.id)
		require.NoError(t, err)
		projects = append(projects, project.directory, filepath.Join(f.home, ".coagent", "processes", processes))
	}
	filter, err := startBlind(command, argv, projects, names)
	require.NoError(t, err, "%s", f.logs.String())
	s.filters = append(s.filters, filter)
}

func (s *blindServer) check(t *testing.T, step string) {
	t.Helper()
	for index, filter := range s.filters {
		filter.mu.Lock()
		refused := append([]string(nil), filter.refused...)
		filter.mu.Unlock()
		require.Empty(t, refused, "step %s, server %d", step, index+1)
	}
	t.Logf("step %s: no refused calls", step)
}

func (s *blindServer) serveProject(t *testing.T) {
	t.Helper()
	f := s.fixture
	id := f.root(t, "")
	s.requireProjectID(t, id, f.project)
	s.check(t, "existing project")
	sent := s.inputTurn(t, id)
	s.requireAgentIsolation(t)
	s.check(t, "first input and tools")
	s.backgroundTurn(t, id)
	s.check(t, "background output")
	s.status(t, id, "trunk")
	discovery := coagentv1connect.NewDiscoveryServiceClient(f.client)
	skills, err := discovery.ListSkills(t.Context(), &coagentv1.ListSkillsRequest{SessionId: id})
	require.NoError(t, err)
	listed := make(map[string]string)
	for _, skill := range skills.GetSkills() {
		listed[skill.GetName()] = skill.GetDescription()
	}
	require.Equal(t, "Check the project marker.", listed["project-check"])
	s.check(t, "status and skills")
	f.send(t, id, "/clear")
	replaced := f.await(t, id, "Session cleared.")
	newID := replaced.GetSessionId()
	require.NotEqual(t, id, newID)
	s.readTurn(t, newID, "clear")
	s.status(t, newID, "trunk")
	s.download(t, id, sent)
	s.check(t, "clear and previous sent file")
	processID := s.backgroundTurn(t, newID)
	s.restart(t, newID, newID, processID)
	s.temporaryTurn(t, discovery)
	s.worktreeTurn(t)
	f.stop(t)
	s.check(t, "shutdown")
	for _, project := range s.projects {
		uses := 0
		for _, filter := range s.filters {
			filter.mu.Lock()
			uses += filter.agentProjects[project.directory]
			filter.mu.Unlock()
		}
		require.Positive(t, uses, "agent never used %s", project.directory)
	}
}

func blindProjectFiles(t *testing.T, project string) {
	t.Helper()
	require.NoError(
		t,
		os.WriteFile(
			filepath.Join(project, "AGENTS.md"),
			[]byte("Project instruction marker: violet lantern.\n"),
			0o600,
		),
	)
	require.NoError(t, os.WriteFile(filepath.Join(project, "payload.txt"), []byte("project payload\n"), 0o600))
	skill := filepath.Join(project, ".claude", "skills", "project-check")
	require.NoError(t, os.MkdirAll(skill, 0o700))
	require.NoError(
		t,
		os.WriteFile(
			filepath.Join(skill, "SKILL.md"),
			[]byte("---\nname: project-check\ndescription: Check the project marker.\n---\nRead the project marker.\n"),
			0o600,
		),
	)
}

func (s *blindServer) status(t *testing.T, id int64, branch string) {
	t.Helper()
	response, err := s.fixture.sessions.GetSessionStatus(t.Context(), &coagentv1.GetSessionStatusRequest{SessionId: id})
	s.check(t, "status")
	require.NoError(t, err)
	require.Equal(t, branch, response.GetEnvironment().GetBranch())
}

func (s *blindServer) temporaryTurn(t *testing.T, discovery coagentv1connect.DiscoveryServiceClient) {
	t.Helper()
	created, err := discovery.CreateProject(
		t.Context(),
		&coagentv1.CreateProjectRequest{Name: "scratch", Temporary: true},
	)
	s.check(t, "temporary project creation")
	require.NoError(t, err)
	require.Equal(t, s.temporary, created.GetPath())
	require.DirExists(t, s.temporary)
	f := s.fixture
	id := f.root(t, s.temporary)
	s.requireProjectID(t, id, s.temporary)
	f.provider.set(func(request processModelRequest) processModelReply {
		if _, ok := request.result("write-scratch"); !ok {
			return processCall(
				"write-scratch",
				"write",
				map[string]any{"file_path": "written.txt", "content": "temporary project text"},
			)
		}
		return processModelReply{Text: "scratch-written"}
	})
	f.send(t, id, "e2e:scratch")
	f.await(t, id, "scratch-written")
	f.idle(t, id)
	content, err := os.ReadFile(filepath.Join(s.temporary, "written.txt"))
	require.NoError(t, err)
	require.Equal(t, "temporary project text", string(content))
	s.check(t, "temporary project turn")
}
