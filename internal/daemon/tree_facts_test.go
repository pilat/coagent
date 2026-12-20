package daemon

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sandboxpolicy"
)

func TestTreeFacts_CarryNoProviderFact(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	project := t.TempDir()
	other := filepath.Join(t.TempDir(), "other-project")
	enabled := true
	writeSourcesFile(t, filepath.Join(project, "private"), "test-marker")
	cfg := &config.Config{UnifiedConfig: &config.UnifiedConfig{
		Providers: map[string]config.ProviderEntry{
			"marker-provider": {
				Driver:  "marker-driver",
				APIKey:  "marker-provider-key",
				SAFile:  "marker-service-account",
				BaseURL: "https://marker-provider.example.test",
				Catalog: "marker-catalog",
			},
		},
		Models: []config.ModelEntry{{
			ID:              "model",
			Name:            "Model Name",
			DisplayName:     "marker-provider/Model Name",
			Provider:        "marker-provider",
			TimeoutSec:      91925,
			MaxTokens:       91925,
			Tags:            []string{"coding"},
			ContextWindow:   200000,
			InputModalities: []string{"text", "image"},
			EffortLevels:    []string{"low", "high"},
			Reasoning: &config.ReasoningSpec{
				Supported: true,
				Efforts:   []string{"low", "high"},
			},
			Pricing: &config.ModelPricing{
				InputPrice:  919.25,
				OutputPrice: 919.25,
			},
		}},
		Managers: []config.ManagerEntry{{
			ID:       "marker-manager",
			Driver:   "marker-manager-driver",
			Enabled:  &enabled,
			BotToken: "marker-manager-token",
			Whisper: &config.ManagerWhisperEntry{
				Provider: "marker-whisper-provider",
				Model:    "marker-whisper-model",
			},
			AllowedUserIDs:   []int64{91925},
			SendChunkDelayMS: 91925,
			PollTimeoutSec:   91925,
		}},
		Tools: config.ToolsConfig{Search: config.SearchToolConfig{
			Provider:   "marker-search-provider",
			APIKey:     "marker-search-key",
			BaseURL:    "https://marker-search.example.test",
			MaxResults: 91925,
			Enabled:    &enabled,
		}},
		Browser: &config.BrowserConfig{
			MCPName: "browser",
			Model:   "model",
			Effort:  "high",
			Tools:   []string{"read"},
		},
		Sandbox: config.SandboxConfig{
			Enabled: true,
			Projects: map[string]sandboxpolicy.ProjectRules{
				project: {Rules: []sandboxpolicy.Rule{{Deny: filepath.Join(project, "private")}}},
				other:   {Rules: []sandboxpolicy.Rule{{Deny: filepath.Join(other, "marker-other-rule")}}},
			},
		},
	}}
	s := &Service{
		config:       cfg,
		environments: environment.New(cfg.UnifiedConfig, nil),
	}
	tree, err := s.treeFacts(7, project, "")
	require.NoError(t, err)
	data, err := json.Marshal(tree)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"display_name":"marker-provider/Model Name"`)
	assert.NotContains(t, string(data), "919.25")
	assert.NotContains(t, string(data), "91925")
	assert.NotContains(t, string(data), other)
	assert.True(t, tree.WebSearch)
	assert.Equal(t, "browser", tree.Browser.MCPServer)
	require.Len(t, tree.Models, 1)
	assert.Equal(t, "marker-provider/Model Name", tree.Models[0].DisplayName)
	assert.Equal(t, []string{"low", "high"}, tree.Models[0].AcceptedEfforts)
	assert.Equal(t, []string{"text", "image"}, tree.Models[0].InputModalities)
	assert.Equal(t, cfg.UnifiedConfig.Sandbox.Projects[project].Rules, tree.Sandbox.ProjectRules)
	tree.Models[0].DisplayName = ""
	data, err = json.Marshal(tree)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "marker-")
}

func TestTreeFacts_SearchAvailability(t *testing.T) {
	disabled := false
	for _, test := range []struct {
		name    string
		unified *config.UnifiedConfig
		search  bool
	}{
		{
			name: "configured provider",
			unified: &config.UnifiedConfig{
				Tools: config.ToolsConfig{
					Search: config.SearchToolConfig{
						Provider: "tavily",
					},
				},
			},
			search: true,
		},
		{
			name: "disabled provider",
			unified: &config.UnifiedConfig{
				Tools: config.ToolsConfig{
					Search: config.SearchToolConfig{
						Provider: "tavily",
						Enabled:  &disabled,
					},
				},
			},
		},
		{
			name:    "no search section",
			unified: &config.UnifiedConfig{},
		},
		{
			name: "nil unified",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := &config.Config{
				UnifiedConfig: test.unified,
			}
			s := &Service{
				config:       cfg,
				environments: environment.New(test.unified, nil),
			}
			tree, err := s.treeFacts(7, t.TempDir(), "")
			require.NoError(t, err)
			assert.Equal(t, test.search, tree.WebSearch)
		})
	}
}
