package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestClearKeepsTheOldRootsWorkDirectory(t *testing.T) {
	for _, name := range []string{"existing", "worktree"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			h := newHarness(t, harnessOptions{respond: trivialRespond, configure: func(cfg *config.Config) {
				cfg.UnifiedConfig = &config.UnifiedConfig{
					ProjectsRoot: t.TempDir(),
				}
			}})
			projectID, err := h.store.GetOrCreateProject(h.ctx, dir)
			require.NoError(t, err)
			var attrs map[string]any
			if name == "worktree" {
				attrs = map[string]any{"repo_root": t.TempDir()}
			}
			id, err := h.mgr.CreateSession(h.ctx, projectID, "", "", attrs)
			require.NoError(t, err)
			previous := h.session(id)
			workDir, err := h.store.GetProjectWorkDir(h.ctx, previous.ProjectID)
			require.NoError(t, err)
			marker := filepath.Join(workDir, "marker")
			require.NoError(t, os.WriteFile(marker, []byte("keep me"), 0o600))
			replacement, err := h.mgr.clear(h.ctx, lifecycleInput(h.ctx, t, h.mgr, id, "/clear"))
			require.NoError(t, err)
			next := h.session(replacement)
			assert.Equal(t, previous.ProjectID, next.ProjectID)
			nextDir, err := h.store.GetProjectWorkDir(h.ctx, next.ProjectID)
			require.NoError(t, err)
			assert.Equal(t, workDir, nextDir)
			assert.NotNil(t, h.session(id).KilledAt)
			if name == "worktree" {
				require.Equal(t, attrs["repo_root"], previous.Attributes["repo_root"])
				assert.Equal(t, previous.Attributes["repo_root"], next.Attributes["repo_root"])
			}

			content, err := os.ReadFile(marker)
			require.NoError(t, err)
			assert.Equal(t, "keep me", string(content))
			require.NoError(t, h.mgr.kill(h.ctx, lifecycleInput(h.ctx, t, h.mgr, replacement, "/kill")))
			assert.NotNil(t, h.session(replacement).KilledAt)
			assert.DirExists(t, workDir)
			content, err = os.ReadFile(marker)
			require.NoError(t, err)
			assert.Equal(t, "keep me", string(content))
		})
	}
}
