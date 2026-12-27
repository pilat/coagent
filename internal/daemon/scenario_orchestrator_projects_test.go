package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/orchestrator"
)

const oldWorktreesDirName = "worktrees"

func TestOrchestratorSpawnRegisteredProjects(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	h := orchestratorProjectHarness(t)
	h.startInboxWake()
	caller := modeRoot(t, h)
	external := filepath.Join(t.TempDir(), "external")
	require.NoError(t, os.MkdirAll(external, 0o755))
	projectID, err := h.store.GetOrCreateProject(h.ctx, external)
	require.NoError(t, err)
	worktreeDir := filepath.Join(home, coagenthome.DirName, oldWorktreesDirName, "repo-01234567", "fix")
	require.NoError(t, os.MkdirAll(worktreeDir, 0o755))
	worktreeID, err := h.store.GetOrCreateProject(h.ctx, worktreeDir)
	require.NoError(t, err)
	vanished := filepath.Join(t.TempDir(), "vanished")
	_, err = h.store.GetOrCreateProject(h.ctx, vanished)
	require.NoError(t, err)
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, []byte("not a directory"), 0o600))
	_, err = h.store.GetOrCreateProject(h.ctx, file)
	require.NoError(t, err)
	below := filepath.Join(file, "below")
	_, err = h.store.GetOrCreateProject(h.ctx, below)
	require.NoError(t, err)

	for _, selection := range []string{"EXTERNAL", external} {
		t.Run("visible repository "+selection, func(t *testing.T) {
			id, name, err := (orchestratorHost{h.mgr}).SpawnSession(h.ctx, caller, orchestrator.SpawnRequest{
				Project: selection,
				Prompt:  "external work",
			})
			require.NoError(t, err)
			assert.Equal(t, "external", name)
			h.waitAnswer(id, "done")
			assertSpawnedRoot(t, h, caller, id, projectID, "external work")
		})
	}

	id, name, err := (orchestratorHost{h.mgr}).SpawnSession(h.ctx, caller, orchestrator.SpawnRequest{
		Project: worktreeDir,
		Prompt:  "old worktree work",
	})
	require.NoError(t, err)
	assert.Equal(t, "fix", name)
	h.waitAnswer(id, "done")
	assertSpawnedRoot(t, h, caller, id, worktreeID, "old worktree work")

	for _, tc := range []struct{ selection, want string }{
		{"vanished", fmt.Sprintf("project %q directory is missing: %s; open an existing project instead", "vanished", vanished)},
		{"file", fmt.Sprintf("project %q path is not a directory: %s; open a project directory instead", "file", file)},
		{"below", fmt.Sprintf("inspect project directory: stat %s: not a directory", below)},
		{"unknown", `no project named "unknown"; known projects: external, fix, initial`},
	} {
		t.Run(tc.selection, func(t *testing.T) {
			before := orchestratorSessionCount(t, h)
			_, _, err := (orchestratorHost{h.mgr}).SpawnSession(h.ctx, caller, orchestrator.SpawnRequest{
				Project: tc.selection,
				Prompt:  "do work",
			})
			require.EqualError(t, err, tc.want)
			assert.Equal(t, before, orchestratorSessionCount(t, h))
		})
	}
}
