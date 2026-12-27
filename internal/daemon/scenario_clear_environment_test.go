package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/git"
)

func TestClearKeepsTheOldRootsWorkDirectory(t *testing.T) {
	for _, name := range []string{"existing", "worktree"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			worktreeName := ""
			if name == "worktree" {
				dir = orchestratorClone(t)
				worktreeName = "api"
			}

			h := newHarness(t, harnessOptions{respond: trivialRespond, configure: func(cfg *config.Config) {
				cfg.UnifiedConfig = &config.UnifiedConfig{
					ProjectsRoot:  t.TempDir(),
					WorktreesRoot: t.TempDir(),
				}
			}})
			controller := newTestController(h.mgr).ForManager("telegram")
			id, err := controller.CreateSession(h.ctx, controllerapi.SessionCreateData{
				WorkDir:      dir,
				WorktreeName: worktreeName,
			})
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
			if worktreeName != "" {
				require.Equal(t, dir, previous.Attributes["repo_root"])
				assert.Equal(t, previous.Attributes["repo_root"], next.Attributes["repo_root"])
				require.Equal(
					t,
					controllerapi.WorktreeOriginController,
					previous.Attributes[controllerapi.SessionAttributeWorktreeOrigin],
				)
				assert.Equal(
					t,
					previous.Attributes[controllerapi.SessionAttributeWorktreeOrigin],
					next.Attributes[controllerapi.SessionAttributeWorktreeOrigin],
				)
				exists, err := git.NewWorktreeClient().BranchExists(h.ctx, dir, worktreeName)
				require.NoError(t, err)
				assert.True(t, exists)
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
