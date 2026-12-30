package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/environment"
)

func TestScenario_ABoxChangePassesItsProjectFolderAndImage(t *testing.T) {
	for _, image := range []string{"", "node:22-bookworm"} {
		t.Run("image="+image, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			e := &changedBoxEnvironment{Service: h.mgr.environments, changed: func(ref environment.BoxRef) {
				assert.Equal(t, h.projectID, ref.ProjectID)
				assert.Equal(t, h.workDir(), ref.WorkDir)
				assert.Equal(t, image, ref.Image, "the act must reach the selected box")
			}}
			h.setEnvironments(e)
			t.Run("remove", func(t *testing.T) {
				require.NoError(t, h.mgr.RemoveBox(h.ctx, h.projectID, image, false))
			})
			t.Run("recreate", func(t *testing.T) {
				require.NoError(t, h.mgr.ReplaceBox(h.ctx, h.projectID, image))
			})
			assert.Equal(t, 1, e.removed)
			assert.Equal(t, 1, e.replaced)
		})
	}
}

func TestScenario_ANamedBoxSendsOnlyItsIdleAgentAway(t *testing.T) {
	for _, act := range []string{"remove", "recreate"} {
		t.Run(act, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			root := h.createRoot(nil)
			tree := h.mgr.treeFacts(h.projectID, h.workDir())
			tree.Image = "node:22-bookworm"
			entry, err := h.mgr.agents.start(root, tree)
			require.NoError(t, err)
			h.reply(root, "work in the named box", "done")
			waitBoxTreeIdle(h, root)
			e := &changedBoxEnvironment{Service: h.mgr.environments, changed: func(ref environment.BoxRef) {
				if ref.Image == tree.Image {
					select {
					case <-entry.gone:
					default:
						t.Error("named box changed before its idle agent left")
					}
				}
			}}
			h.setEnvironments(e)
			change := func(image string) error {
				if act == "remove" {
					return h.mgr.RemoveBox(h.ctx, h.projectID, image, false)
				}
				return h.mgr.ReplaceBox(h.ctx, h.projectID, image)
			}
			require.NoError(t, change(""))
			assert.Same(t, entry, h.treeAgent(root), "an act on the default box must leave the named agent alone")
			require.NoError(t, change(tree.Image))
			assert.Nil(t, h.treeAgent(root))
			assert.Empty(t, lossErrorRows(h, root))
		})
	}
}
