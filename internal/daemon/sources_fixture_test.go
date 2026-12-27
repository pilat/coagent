package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

type sourcesFixture struct {
	home    string
	project string
	plugin  string
}

type sourcesRequests struct {
	mu       sync.Mutex
	requests []providerRequest
}

func newSourcesFixture(t *testing.T) sourcesFixture {
	t.Helper()
	home := t.TempDir()
	f := sourcesFixture{
		home:    home,
		project: filepath.Join(home, "project"),
		plugin: filepath.Join(
			home,
			".coagent",
			"cache",
			"marketplaces",
			"fixture-owner",
			"fixture-repo",
			"plugins",
			"plug",
		),
	}
	f.isolate(t)
	f.plant(t)
	return f
}

func (f sourcesFixture) isolate(t *testing.T) {
	t.Helper()
	home := f.home
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, "XDG_") && strings.HasSuffix(name, "_HOME") {
			t.Setenv(name, filepath.Join(home, name))
		}
	}
	bin := filepath.Join(home, "empty-bin")
	require.NoError(t, os.MkdirAll(bin, 0o700))
	t.Setenv("PATH", bin)
	t.Setenv("SHELL", filepath.Join(bin, "no-shell"))
	t.Setenv("USER", "fixture-user")
	t.Setenv("LOGNAME", "fixture-user")
	temporary := filepath.Join(home, "tmp")
	require.NoError(t, os.MkdirAll(temporary, 0o700))
	t.Setenv("TMPDIR", temporary)
}

func (f sourcesFixture) plant(t *testing.T) {
	t.Helper()
	home := f.home
	writeSourcesFile(t, filepath.Join(home, ".coagent", "AGENTS.md"), "Global instructions before.\n")
	writeSourcesFile(t, filepath.Join(home, ".coagent", "skills", "global-guide", "SKILL.md"),
		skillDoc("global-guide", "Global guide description", "Global guide body."))
	writeSourcesFile(t, filepath.Join(home, ".coagent", "agents", "global-type.md"),
		sourcesAgentDoc("global-type", "Global type description", "Global type before."))
	writeSourcesFile(t, filepath.Join(f.plugin, ".claude-plugin", "plugin.json"), `{"name":"plug","version":"1.0.0"}`)
	writeSourcesFile(t, filepath.Join(f.plugin, "skills", "market-guide", "SKILL.md"),
		skillDoc("market-guide", "Marketplace guide description", "Marketplace guide body."))
	writeSourcesFile(t, filepath.Join(f.plugin, "agents", "market-type.md"),
		sourcesAgentDoc("market-type", "Marketplace type description", "Marketplace type prompt."))
	writeSourcesFile(t, filepath.Join(f.project, "AGENTS.md"), "Project instructions.\n")
	writeSourcesFile(t, filepath.Join(f.project, ".claude", "skills", "project-guide", "SKILL.md"),
		skillDoc("project-guide", "Project guide description", "Project guide body."))
	writeSourcesFile(t, filepath.Join(f.project, ".claude", "agents", "project-type.md"),
		sourcesAgentDoc("project-type", "Project type description", "Project type prompt."))
}

func (f sourcesFixture) harness(t *testing.T, respond func(string, []llmwire.Message) *llmwire.Response,
	requests *sourcesRequests,
) *harness {
	t.Helper()
	return newHarness(t, harnessOptions{
		respond:        respond,
		observeRequest: requests.record,
		configure: func(cfg *config.Config) {
			cfg.WorkDir = f.project
			cfg.UnifiedConfig = &config.UnifiedConfig{
				Models: []config.ModelEntry{
					{
						ID:            "fake-model",
						Name:          "Fixture Primary",
						DisplayName:   "Fixture Display",
						Tags:          []string{"coding", "careful"},
						ContextWindow: 200000,
						EffortLevels:  []string{"low", "high"},
						DefaultEffort: "high",
						Reasoning:     &config.ReasoningSpec{Supported: true, Efforts: []string{"low", "high"}},
					},
					{
						ID:            "fixture-fast",
						Name:          "Fixture Fast",
						Tags:          []string{"fast"},
						ContextWindow: 200000,
					},
				},
				Marketplaces: []config.MarketplaceEntry{{
					URL:     "github.com/fixture-owner/fixture-repo",
					Plugins: []string{"plug"},
				}},
				Browser: &config.BrowserConfig{MCPName: "surface"},
			}
			cfg.UnifiedConfig.Sandbox.Enabled = false
			search := false
			cfg.UnifiedConfig.Tools.Search.Enabled = &search
		},
	})
}

func (f sourcesFixture) addMCP(t *testing.T, h *harness) {
	t.Helper()
	executable, err := os.Executable()
	require.NoError(t, err)
	for _, name := range []string{"ordinary", "surface"} {
		require.NoError(t, h.mgr.mcpStore.Add(h.ctx, &h.projectID, sessionwire.MCPServer{
			Name:    name,
			Command: executable,
			Args:    sourcesProcessArgs(name),
			Enabled: true,
		}))
	}
}

func (f sourcesFixture) hook(t *testing.T, marker string) {
	t.Helper()
	executable, err := os.Executable()
	require.NoError(t, err)
	settings, err := json.Marshal(map[string]any{
		"hooks": map[string]any{"PreToolUse": []any{map[string]any{
			"matcher": "ls",
			"hooks": []any{map[string]any{
				"type":    "command",
				"command": executable,
				"args":    sourcesProcessArgs(marker),
			}},
		}}},
	})
	require.NoError(t, err)
	writeSourcesFile(t, filepath.Join(f.home, ".coagent", "settings.json"), string(settings))
}

func (r *sourcesRequests) record(request providerRequest) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests = append(r.requests, request)
}

func (r *sourcesRequests) forSession(t *testing.T, id int64) []providerRequest {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	var requests []providerRequest
	for _, request := range r.requests {
		parts := strings.Split(request.SessionID, ":")
		if parts[len(parts)-1] == strconv.FormatInt(id, 10) {
			requests = append(requests, request)
		}
	}
	require.NotEmpty(t, requests, "no model request for session %d", id)
	return requests
}

func sourcesAgentDoc(name, description, prompt string) string {
	return "---\nname: " + name + "\ndescription: " + description + "\n---\n" + prompt + "\n"
}

func sourcesProcessArgs(mode string) []string {
	return []string{"-test.run=^TestHarnessScenario_SessionOpeningBytes$", "-session-opening-process=" + mode}
}

func writeSourcesFile(t *testing.T, path, text string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
}

func (f sourcesFixture) park(t *testing.T, path, name string) {
	t.Helper()
	dir := filepath.Join(f.home, ".Trash")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.Rename(path, filepath.Join(dir, name)))
}
