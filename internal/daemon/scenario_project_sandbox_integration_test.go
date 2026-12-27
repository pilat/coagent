//go:build linux

package daemon

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llm/llmtest"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/safefile"
	"github.com/pilat/coagent/internal/sandboxpolicy"
)

func TestScenario_TwoProjectsKeepTheirOwnSandboxRules(t *testing.T) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap is not installed")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/false")
	base := t.TempDir()
	first := filepath.Join(base, "first-project")
	second := filepath.Join(base, "second-project")
	firstFile := filepath.Join(first, "first.txt")
	secondFile := filepath.Join(second, "second.txt")
	writeSourcesFile(t, firstFile, "first project marker\n")
	writeSourcesFile(t, secondFile, "second project marker\n")
	h := newHarness(t, harnessOptions{
		respond: projectSandboxRespond(firstFile, secondFile),
		configure: func(cfg *config.Config) {
			cfg.WorkDir = first
			cfg.UnifiedConfig = &config.UnifiedConfig{
				Sandbox: config.SandboxConfig{
					Enabled: true,
					Projects: map[string]sandboxpolicy.ProjectRules{
						first:  {Rules: []sandboxpolicy.Rule{{Deny: firstFile}}},
						second: {Rules: []sandboxpolicy.Rule{{Deny: secondFile}}},
					},
				},
			}
		},
	})
	collector := h.collect()
	firstRoot := h.ask("READ_FIRST_PROJECT", "sandbox checked")
	secondProject := testProject(t, h.store, second)
	secondRoot, err := h.mgr.Send(h.ctx, secondProject, "READ_SECOND_PROJECT", "fake-model", nil)
	require.NoError(t, err)
	h.waitAnswer(secondRoot, "sandbox checked")

	for _, session := range []struct {
		id      int64
		visible string
		hidden  string
	}{
		{id: firstRoot, visible: "second project marker", hidden: "first project marker"},
		{id: secondRoot, visible: "first project marker", hidden: "second project marker"},
	} {
		messages := h.messages(session.id)
		require.NoError(t, llmtest.ValidateToolPairing(messages))
		denied := toolResultForCallID(messages, "read-own")
		require.NotNil(t, denied)
		assert.True(t, denied.ToolError)
		assert.Contains(t, denied.Content, safefile.DeniedMessage)
		assert.NotContains(t, denied.Content, session.hidden)
		allowed := toolResultForCallID(messages, "read-other")
		require.NotNil(t, allowed)
		assert.False(t, allowed.ToolError)
		assert.Contains(t, allowed.Content, session.visible)
		trace := collector.waitIdleAfter(session.id, "sandbox checked")
		assert.Equal(t, 1, countPublishedMessage(trace, session.id, "sandbox checked"))
	}
}

func projectSandboxRespond(first, second string) func(string, []llmwire.Message) *llmwire.Response {
	return func(_ string, messages []llmwire.Message) *llmwire.Response {
		own := first
		other := second
		if hasUserContaining(messages, "READ_SECOND_PROJECT") {
			own = second
			other = first
		}
		for _, call := range []struct {
			id   string
			path string
		}{
			{id: "read-own", path: own},
			{id: "read-other", path: other},
		} {
			if toolResultForCallID(messages, call.id) != nil {
				continue
			}
			params, err := json.Marshal(map[string]string{"file_path": call.path})
			if err != nil {
				panic(err)
			}
			return callReply(call.id, "read", string(params))
		}
		return textReply("sandbox checked")
	}
}
