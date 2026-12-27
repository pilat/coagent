package daemon

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/projectpath"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool/builtin"
)

func TestOrchestratorListSessions(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	h := newHarness(t, harnessOptions{respond: func(_ string, _ []llmwire.Message) *llmwire.Response {
		once.Do(func() { close(entered) })
		<-release
		return textReply("done")
	}})
	defer closeOnce(release)
	h.startInboxWake()
	caller := modeRoot(t, h)
	idle := h.createRoot(nil)
	require.NoError(t, h.store.SetSessionTitle(h.ctx, idle, "needle"))
	stopped := h.createRoot(nil)
	require.NoError(t, h.store.UpdateSessionStatus(h.ctx, stopped, sessionwire.SessionStatusStopped))
	parked := h.createRoot(nil)
	fireOrchestratorBudget(t, h, parked)
	foreign := h.createRoot(nil)
	child := h.createUnlinkedChild(caller)
	running := h.send("hold", nil)
	waitForScenarioSignal(t, entered, "running root")
	entries, total, err := (orchestratorHost{h.mgr}).ListSessions(h.ctx, caller, "")
	require.NoError(t, err)
	assert.Equal(t, 6, total)
	states := make(map[int64]string)
	for _, entry := range entries {
		states[entry.ID] = entry.State
		assert.False(t, entry.Activity.IsZero())
		assert.Equal(t, entry.ID == caller, entry.Self)
		assert.False(t, entry.Spawned)
	}
	assert.Equal(
		t,
		map[int64]string{
			caller:  "idle",
			idle:    "idle",
			stopped: "stopped",
			parked:  "parked",
			running: "running",
			foreign: "idle",
		},
		states,
	)
	assert.NotContains(t, states, child)
	filtered, matched, err := (orchestratorHost{h.mgr}).ListSessions(h.ctx, caller, "NEEDLE")
	require.NoError(t, err)
	require.Len(t, filtered, 1)
	assert.Equal(t, 1, matched)
	assert.Equal(t, idle, filtered[0].ID)
	for range 16 {
		h.createRoot(nil)
	}
	entries, total, err = (orchestratorHost{h.mgr}).ListSessions(h.ctx, caller, "")
	require.NoError(t, err)
	assert.Len(t, entries, 20)
	assert.Equal(t, 22, total)
}

func TestOrchestratorSpawn(t *testing.T) {
	h := orchestratorProjectHarness(t)
	h.startInboxWake()
	caller := modeRoot(t, h)
	project, path := orchestratorProject(t, h, "named")
	require.NoError(t, h.store.SetChatFocus(h.ctx, "owner", "chat", caller))
	require.NoError(t, h.store.BindChat(h.ctx, "owner", "empty"))
	for _, selection := range []string{"NaMeD", path} {
		id, where, err := (orchestratorHost{h.mgr}).SpawnSession(h.ctx, caller, orchestrator.SpawnRequest{
			Project: selection,
			Prompt:  "fix the login bug",
		})
		require.NoError(t, err)
		assert.Equal(t, "named", where)
		h.waitAnswer(id, "done")
		assertSpawnedRoot(t, h, caller, id, project, "fix the login bug")
	}
	focus, cursor, entered, err := h.store.ChatCursor(h.ctx, "owner", "chat")
	require.NoError(t, err)
	assert.Equal(t, caller, focus)
	assert.Zero(t, cursor)
	assert.False(t, entered)
	focus, err = h.store.ChatFocus(h.ctx, "owner", "empty")
	require.NoError(t, err)
	assert.Zero(t, focus)
	hidden, hiddenPath := orchestratorProject(t, h, "hidden")
	_, err = h.db.ExecContext(h.ctx, "UPDATE projects SET hidden = 1 WHERE id = ?", hidden)
	require.NoError(t, err)
	known, err := h.store.GetProjectName(h.ctx, h.projectID)
	require.NoError(t, err)
	names := []string{known, "named"}
	slices.Sort(names)
	stale := filepath.Join(t.TempDir(), "stale")
	_, err = h.store.GetOrCreateProject(h.ctx, stale)
	require.NoError(t, err)
	for _, selection := range []string{"missing", "hidden", hiddenPath} {
		before := orchestratorSessionCount(t, h)
		_, _, err := (orchestratorHost{h.mgr}).SpawnSession(h.ctx, caller, orchestrator.SpawnRequest{
			Project: selection,
			Prompt:  "do work",
		})
		require.EqualError(
			t,
			err,
			fmt.Sprintf("no project named %q; known projects: %s", selection, strings.Join(names, ", ")),
		)
		assert.Equal(t, before, orchestratorSessionCount(t, h))
	}
	for _, selection := range []string{"stale", stale} {
		_, _, err := (orchestratorHost{h.mgr}).SpawnSession(h.ctx, caller, orchestrator.SpawnRequest{
			Project: selection,
			Prompt:  "do work",
		})
		require.EqualError(t, err, fmt.Sprintf(
			"project %q directory is missing: %s; open an existing project instead", selection, stale))
	}
	_, first := orchestratorProject(t, h, "api")
	_, second := orchestratorProject(t, h, "api")
	paths := []string{first, second}
	slices.Sort(paths)
	_, _, err = (orchestratorHost{h.mgr}).SpawnSession(h.ctx, caller, orchestrator.SpawnRequest{
		Project: "api",
		Prompt:  "do work",
	})
	require.EqualError(t, err, `project name "api" is ambiguous; use one of: `+strings.Join(paths, ", "))
}

func TestOrchestratorSpawnCapacity(t *testing.T) {
	h := orchestratorProjectHarness(t)
	h.startInboxWake()
	caller := modeRoot(t, h)
	path, err := h.store.GetProjectWorkDir(h.ctx, h.projectID)
	require.NoError(t, err)
	held := 0
	t.Cleanup(func() {
		for held > 0 {
			h.mgr.runners.release(false, 0)
			held--
		}
	})
	for range maxTotal - spawnHeadroom + 1 {
		require.True(t, h.mgr.runners.tryAdmit(false, 0))
		held++
	}
	before := orchestratorSessionCount(t, h)
	_, _, err = (orchestratorHost{h.mgr}).SpawnSession(h.ctx, caller, orchestrator.SpawnRequest{
		Project: path,
		Prompt:  "new work",
	})
	require.EqualError(
		t,
		err,
		fmt.Sprintf(
			"daemon is near its session capacity (%d of %d running); try again after some sessions finish",
			held,
			maxTotal,
		),
	)
	assert.Equal(t, before, orchestratorSessionCount(t, h))
	h.mgr.runners.release(false, 0)
	held--
	id, _, err := (orchestratorHost{h.mgr}).SpawnSession(h.ctx, caller, orchestrator.SpawnRequest{
		Project: path,
		Prompt:  "new work",
	})
	require.NoError(t, err)
	h.waitAnswer(id, "done")
	assert.Equal(t, before+1, orchestratorSessionCount(t, h))
}

func TestOrchestratorSpawnRefusesAWorktree(t *testing.T) {
	const want = "coagent no longer creates worktrees; call spawn_session again without worktree, " +
		"and the new session works in the project's own folder; " +
		"a folder made with git becomes a project only once the operator registers it, for example by opening a session in it"

	h := orchestratorProjectHarness(t)
	caller := modeRoot(t, h)
	path, err := h.store.GetProjectWorkDir(h.ctx, h.projectID)
	require.NoError(t, err)
	beforeSessions := orchestratorSessionCount(t, h)
	beforeProjects, err := h.store.ListProjects(h.ctx)
	require.NoError(t, err)
	t.Run("host", func(t *testing.T) {
		_, _, err := (orchestratorHost{s: h.mgr}).SpawnSession(h.ctx, caller, orchestrator.SpawnRequest{
			Project:  path,
			Prompt:   "do work",
			Worktree: "api",
		})
		require.ErrorIs(t, err, controllerapi.ErrWorktreeCreation)
		require.EqualError(t, err, want)
	})
	t.Run("tool", func(t *testing.T) {
		args, err := json.Marshal(map[string]string{"project": path, "worktree": "api", "prompt": "do work"})
		require.NoError(t, err)
		agent := h.agentClient(caller)
		for _, candidate := range builtin.NewOrchestratorTools(agent, caller) {
			if candidate.ID() != orchestrator.IDSpawnSession {
				continue
			}

			result, err := candidate.Execute(h.ctx, args)
			require.EqualError(t, err, want)
			assert.Nil(t, result)

			return
		}

		t.Fatal("orchestrator tool missing")
	})
	assert.Equal(t, beforeSessions, orchestratorSessionCount(t, h))
	afterProjects, err := h.store.ListProjects(h.ctx)
	require.NoError(t, err)
	assert.Len(t, afterProjects, len(beforeProjects))
}

func assertSpawnedRoot(t *testing.T, h *harness, caller, id, project int64, prompt string) {
	t.Helper()
	record := h.session(id)
	assert.Equal(t, project, record.ProjectID)
	assert.NotContains(t, record.Attributes, "manager_id")
	assert.Equal(t, prompt, record.Attributes[controllerapi.SessionAttributeTitle])
	assert.Equal(t, caller, controllerapi.SpawnedBy(record.Attributes))
	assert.NotContains(t, record.Attributes, controllerapi.SessionAttributeOrchestrator)
	assert.Zero(t, record.ParentID)
	assert.Zero(t, record.RootID)
	assert.Nil(t, h.link(id))
	var source, raw, attrs string
	require.NoError(
		t,
		h.db.QueryRowContext(h.ctx, "SELECT source,raw_content,attributes FROM session_inbox WHERE session_id = ?", id).
			Scan(&source, &raw, &attrs),
	)
	assert.Equal(t, "agent", source)
	assert.Equal(t, prompt, raw)
	var attributes map[string]any
	require.NoError(t, json.Unmarshal([]byte(attrs), &attributes))
	assert.InDelta(t, float64(caller), attributes[sessionwire.InputAttributeSenderSessionID], 0)
	assert.NotEmpty(t, attributes[sessionwire.InputAttributeSenderName])
	assert.Contains(t, attributes, sessionwire.InputAttributeSenderTitle)
	var rows int
	require.NoError(
		t,
		h.db.QueryRowContext(h.ctx, "SELECT count(*) FROM session_inbox WHERE session_id = ?", id).Scan(&rows),
	)
	assert.Equal(t, 1, rows)
	var started bool
	require.NoError(t, h.db.QueryRowContext(h.ctx,
		"SELECT episode_started_at IS NOT NULL FROM sessions WHERE id = ?", id).Scan(&started))
	assert.True(t, started)
	require.NoError(t, h.db.QueryRowContext(h.ctx,
		"SELECT count(*) FROM session_watches WHERE watcher_id = ? AND target_id = ?", caller, id).Scan(&rows))
	assert.Equal(t, 1, rows)
}

func orchestratorProject(t *testing.T, h *harness, name string) (int64, string) {
	t.Helper()
	path := filepath.Join(projectpath.ResolveRoot(h.mgr.config.UnifiedConfig), filepath.Base(t.TempDir()))
	require.NoError(t, os.MkdirAll(path, 0o755))
	result, err := h.db.ExecContext(h.ctx, "INSERT INTO projects (work_dir, name) VALUES (?, ?)", path, name)
	require.NoError(t, err)
	id, err := result.LastInsertId()
	require.NoError(t, err)
	return id, path
}

func orchestratorProjectHarness(t *testing.T, responses ...func(string, []llmwire.Message) *llmwire.Response) *harness {
	t.Helper()
	root := t.TempDir()
	respond := trivialRespond
	if len(responses) > 0 {
		respond = responses[0]
	}
	return newHarness(t, harnessOptions{respond: respond, configure: func(cfg *config.Config) {
		cfg.WorkDir = filepath.Join(root, "initial")
		require.NoError(t, os.MkdirAll(cfg.WorkDir, 0o755))
		cfg.UnifiedConfig = &config.UnifiedConfig{ProjectsRoot: root + "/."}
	}})
}

func orchestratorSessionCount(t *testing.T, h *harness) int {
	t.Helper()
	var rows int
	require.NoError(t, h.db.QueryRowContext(h.ctx, "SELECT count(*) FROM sessions").Scan(&rows))
	return rows
}
