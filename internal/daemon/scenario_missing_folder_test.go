package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

type unboxedToolsEnvironment struct {
	environment.Service
}

func TestScenario_ABoxedTreeReportsItsMissingFolder(t *testing.T) {
	for _, activity := range []string{"cold", "idle", "process"} {
		t.Run(activity, func(t *testing.T) {
			h := newHarness(t, harnessOptions{
				respond: trivialRespond,
				configure: func(cfg *config.Config) {
					cfg.UnifiedConfig = &config.UnifiedConfig{Sandbox: config.SandboxConfig{Enabled: true}}
				},
			})
			h.mgr.environments = unboxedToolsEnvironment{Service: h.mgr.environments}
			root := h.createRoot(nil)

			if activity != "cold" {
				h.reply(root, "warm the agent", "done")
			}

			if activity == "process" {
				seedIdleProcess(t, h, root, false)
			}

			previous := h.treeAgent(root)
			workDir := h.workDir()
			displaced := filepath.Join(t.TempDir(), "displaced")
			require.NoError(t, os.Rename(workDir, displaced))

			failures := func(text string) bool {
				return strings.Contains(text, "Session error")
			}

			for range 2 {
				h.say(root, "the folder is gone")
				h.waitUntil("the missing folder is reported", func() bool {
					return h.countOutbox(root, failures) != 0 && !h.mgr.HasActiveLoop(root)
				})
			}

			want := fmt.Sprintf("assemble session: resolve project root: directory %q does not exist", workDir)
			assert.Equal(t, 1, h.countOutbox(root, failures))
			assert.Equal(t, 1, h.countOutbox(root, func(text string) bool {
				return strings.Contains(text, want)
			}))
			assert.Same(t, previous, h.treeAgent(root), "a missing folder neither starts nor ends an agent")

			require.NoError(t, os.Rename(displaced, workDir))
			h.reply(root, "the folder is back", "done")

			if previous != nil {
				assert.Same(t, previous, h.treeAgent(root), "the same folder keeps its agent")
			}

			assert.Equal(t, 1, h.countOutbox(root, failures))
		})
	}
}

// Sandbox keeps the harness tools on the host while the daemon's sandbox setting is on.
func (unboxedToolsEnvironment) Sandbox(string, string) (sessionwire.Sandbox, error) {
	return sessionwire.Sandbox{}, nil
}
