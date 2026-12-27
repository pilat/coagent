package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

)

func TestScenario_ATreeReportsItsMissingFolder(t *testing.T) {
	for _, activity := range []string{"cold", "idle", "process"} {
		t.Run(activity, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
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
