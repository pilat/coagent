package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

type unavailableOpeningMemories struct {
	agentserver.Memories
}

func TestScenario_AnAgentThatCannotStartLeavesNoModelRight(t *testing.T) {
	for _, kind := range []string{"project rules", "web directory"} {
		t.Run(kind, func(t *testing.T) {
			h := failingTreeHarness(t, kind)
			collector := h.collect()
			root := h.createRoot(nil)
			input, err := h.store.Enqueue(h.ctx, sessionstore.Input{
				SessionID: root,
				Source:    sessionwire.InputSourceUser,
				Content:   "keep this pending",
			})
			require.NoError(t, err)
			for range 2 {
				before := len(collector.snapshot())
				require.NoError(t, h.mgr.start(h.ctx, root))
				h.waitUntil("failed start settles", func() bool { return !h.mgr.HasActiveLoop(root) })
				collector.waitFor(
					t,
					"failed start attempt's idle",
					func(events []controllerapi.SessionNotification) bool {
						return hasStateEvent(events[before:], root, controllerapi.StateIdle)
					},
				)
			}
			rows := h.outbox(root)
			require.Len(t, rows, 1)
			prefix := "assemble session: select project sandbox rules: "
			if kind == "web directory" {
				prefix = "assemble session: prepare the masked web directory: "
			}
			assert.Contains(t, rows[0].Content, prefix)
			assert.Contains(t, rows[0].Content, "The session is still alive — send a message to retry.")
			assert.Equal(t, []string{rows[0].Content}, visibleEventMessages(collector.snapshot(), root))
			pending, err := h.store.PeekPending(h.ctx, root)
			require.NoError(t, err)
			assert.Equal(t, input.Input.ID, pending.ID)
			assert.Nil(t, h.treeAgent(root))
			token, err := h.mgr.agents.server.Open(root, sessionwire.Tree{})
			require.NoError(t, err)
			client := agentclient.New(h.mgr.agents.server.Transport(), token)
			_, err = client.Model(root).Chat(h.ctx, llmwire.Request{
				Model:  "fake-model",
				Effort: config.StoredEffort(h.session(root).ReasoningLevel),
			})
			require.ErrorContains(t, err, "may not call model")
		})
	}
}

func TestOpenSession_AMemoryReadFailureStillOpensWithoutMemories(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	h.mgr.memories = unavailableOpeningMemories{}
	record := h.session(root)
	opening, err := h.mgr.openSession(h.ctx, root, record, record, false)
	require.NoError(t, err)
	assert.Empty(t, opening.Memories)
}

func (unavailableOpeningMemories) ListMemoryTexts(ctx context.Context, projectID int64) ([]sessionwire.Memory, error) {
	return nil, errors.New("memory inventory unavailable")
}

func failingTreeHarness(t *testing.T, kind string) *harness {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/false")
	section := config.SandboxConfig{Enabled: true}
	if kind == "project rules" {
		key := filepath.Join(home, "unresolvable-project")
		require.NoError(t, os.Symlink(key, key))
		section.Projects = map[string]sandboxpolicy.ProjectRules{key: {}}
	} else {
		writeSourcesFile(t, filepath.Join(home, ".coagent", "web"), "test-marker")
	}

	return newHarness(t, harnessOptions{
		respond: trivialRespond,
		configure: func(cfg *config.Config) {
			cfg.UnifiedConfig = &config.UnifiedConfig{Sandbox: section}
		},
	})
}
