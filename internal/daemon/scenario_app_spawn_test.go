package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/controllerapi"
)

func TestAppSpawnRefusals(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	h := newAppModelHarness(t)
	_, path := registerScenarioProject(t, h, "private-project-name")
	unknown := t.TempDir()
	t.Run("same missing project refusal within and outside project scope", func(t *testing.T) {
		controllers := newTestController(h.mgr)
		for _, projects := range [][]string{{h.workDir()}, {unknown}} {
			_, err := controllers.ForApp("bot", projects).
				CreateSession(h.ctx, controllerapi.SessionCreateData{WorkDir: unknown})
			require.EqualError(t, err, fmt.Sprintf("no project at %q", unknown))
		}
	})
	for _, selection := range []string{unknown, "private-project-name"} {
		_, err := h.mgr.SpawnForApp(h.ctx, "bot", selection, "")
		require.EqualError(t, err, fmt.Sprintf("no project at %q", selection))
		if selection == unknown {
			assert.NotContains(t, err.Error(), "private-project-name")
		}
	}
	worktreeDir := filepath.Join(home, coagenthome.DirName, oldWorktreesDirName, "repo-01234567", "fix")
	require.NoError(t, os.MkdirAll(worktreeDir, 0o755))
	projectID, err := h.store.GetOrCreateProject(h.ctx, worktreeDir)
	require.NoError(t, err)
	id, err := h.mgr.SpawnForApp(h.ctx, "bot", worktreeDir, "")
	require.NoError(t, err)
	assert.Equal(t, projectID, h.session(id).ProjectID)
	before := scenarioSessionCount(t, h)
	for _, model := range []string{"plain", "missing", " fast ", "fake-model", "inherit"} {
		_, err = h.mgr.SpawnForApp(h.ctx, "bot", unknown, model)
		require.EqualError(t, err, fmt.Sprintf(
			"model %q is not an advertised tagged candidate; choose one of: fast, deep, or omit model for the daemon's default model",
			model,
		))
		assert.Equal(t, before, scenarioSessionCount(t, h))
	}
	held := 0
	t.Cleanup(func() {
		for held > 0 {
			h.mgr.runners.release(false, 0)
			held--
		}
	})
	for range maxTotal - spawnHeadroom {
		require.True(t, h.mgr.runners.tryAdmit(false, 0))
		held++
	}
	require.Equal(t, spawnHeadroom, h.mgr.runners.freeSlots())
	_, err = h.mgr.SpawnForApp(h.ctx, "bot", path, "")
	require.NoError(t, err)
	assert.Equal(t, before+1, scenarioSessionCount(t, h))

	require.True(t, h.mgr.runners.tryAdmit(false, 0))
	held++
	_, err = h.mgr.SpawnForApp(h.ctx, "bot", path, "")
	require.EqualError(t, err, fmt.Sprintf(
		"daemon is near its session capacity (%d of %d running); try again after some sessions finish", held, maxTotal))
	assert.Equal(t, before+1, scenarioSessionCount(t, h))
}

func TestAppSpawnRefusesUnavailableProjects(t *testing.T) {
	h := newAppHarness(t)
	missing := filepath.Join(t.TempDir(), "missing")
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, []byte("not a directory"), 0o600))
	below := filepath.Join(file, "below")
	hidden, hiddenPath := registerScenarioProject(t, h, "hidden")
	_, err := h.db.ExecContext(h.ctx, "UPDATE projects SET hidden = 1 WHERE id = ?", hidden)
	require.NoError(t, err)
	for _, path := range []string{missing, file, below} {
		_, err := h.store.GetOrCreateProject(h.ctx, path)
		require.NoError(t, err)
	}
	before := scenarioSessionCount(t, h)
	for _, tc := range []struct{ name, path, want string }{
		{"missing folder", missing, fmt.Sprintf("project %q directory is missing: %s; open an existing project instead", missing, missing)},
		{"file", file, fmt.Sprintf("project %q path is not a directory: %s; open a project directory instead", file, file)},
		{"below", below, fmt.Sprintf("inspect project directory: stat %s: not a directory", below)},
		{"hidden project", hiddenPath, fmt.Sprintf("no project at %q", hiddenPath)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := h.mgr.SpawnForApp(h.ctx, "bot", tc.path, "")
			require.EqualError(t, err, tc.want)
			assert.Equal(t, before, scenarioSessionCount(t, h))
		})
	}
}

func TestAppSpawnRefusesModelsWithoutCandidates(t *testing.T) {
	h := newAppHarness(t)
	before := scenarioSessionCount(t, h)
	_, err := h.mgr.SpawnForApp(h.ctx, "bot", h.workDir(), "fast")
	require.EqualError(
		t,
		err,
		`model "fast" is not an advertised tagged candidate; no tagged models are configured, so omit model for the daemon's default model`,
	)
	assert.Equal(t, before, scenarioSessionCount(t, h))
}
