package sessionbuild

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llm"
	"github.com/pilat/coagent/internal/registry"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestBuildPromptModelIdentity(t *testing.T) {
	for _, tc := range []struct {
		name    string
		display string
		stored  string
		want    string
		levels  []string
		missing bool
	}{
		{
			name:    "effort",
			display: "Display",
			stored:  "high",
			want:    "Display (model), effort high",
			levels:  []string{"low", "high"},
		},
		{
			name:    "stored fallback",
			display: "Display",
			want:    "Display (model), effort low",
			levels:  []string{"low", "high"},
		},
		{
			name:    "unsupported stored level",
			display: "Display",
			stored:  "medium",
			want:    "Display (model), effort low",
			levels:  []string{"low", "high"},
		},
		{
			name:    "narrowed catalog",
			display: "Display",
			stored:  "high",
			want:    "Display (model), effort low",
			levels:  []string{"low"},
		},
		{
			name:    "no levels",
			display: "Display",
			stored:  "medium",
			want:    "Display (model)",
		},
		{
			name:   "name fallback",
			stored: "high",
			want:   "Name (model), effort high",
			levels: []string{"high"},
		},
		{
			name:    "missing",
			stored:  "high",
			want:    "model",
			missing: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := &config.Config{Model: "model", UnifiedConfig: &config.UnifiedConfig{}}
			if !tc.missing {
				cfg.UnifiedConfig.Models = []config.ModelEntry{
					{ID: "model", Name: "Name", DisplayName: tc.display, EffortLevels: tc.levels},
				}
				cfg.UnifiedConfig.Models[0].Reasoning = &config.ReasoningSpec{Supported: true, Efforts: tc.levels}
			}
			in := BuildInput{
				Tree:    sessionwire.Tree{Models: testCatalog(cfg.UnifiedConfig)},
				ModelID: cfg.Model,
				Record: &sessionwire.SessionRecord{
					ID:             1,
					ReasoningLevel: tc.stored,
				},
			}
			level := config.StoredEffort(in.Record.ReasoningLevel)
			facts := modelFacts(in.Tree.Models, in.ModelID, level)
			assert.Equal(t, level, facts.Effort)
			for _, agent := range []registry.AgentType{registry.AgentTypeBuild, registry.AgentTypeExplore, registry.AgentTypeBrowser} {
				cfg, ok := registry.NewSet(nil, sessionwire.Browser{}).Get(agent)
				require.True(t, ok)
				prompt := buildPrompt(in, cfg, nil, facts).SystemPrompt()
				assert.Contains(t, prompt, "You are running on "+tc.want+". Trust this over anything said earlier")
				if len(tc.levels) == 0 {
					assert.NotContains(t, modelSection(in.Tree.Models, "model", level), ", effort ")
				}
			}
		})
	}
}

func TestModelIdentityMatchesRequestEffort(t *testing.T) {
	for _, tc := range []struct {
		name          string
		stored        string
		defaultEffort string
		want          string
		levels        []string
		allowlist     []string
	}{
		{
			name:          "missing stored level",
			defaultEffort: "high",
			want:          "low",
			levels:        []string{"low", "high"},
			allowlist:     []string{"low", "high"},
		},
		{
			name:          "unsupported stored level",
			stored:        "medium",
			defaultEffort: "high",
			want:          "low",
			levels:        []string{"low", "high"},
			allowlist:     []string{"low", "high"},
		},
		{
			name:          "narrowed catalog",
			stored:        "high",
			defaultEffort: "low",
			want:          "low",
			levels:        []string{"low"},
			allowlist:     []string{"low"},
		},
		{
			name:          "supported stored level",
			stored:        "high",
			defaultEffort: "high",
			want:          "high",
			levels:        []string{"low", "high"},
			allowlist:     []string{"low", "high"},
		},
		{
			name:          "any effort",
			stored:        "max",
			defaultEffort: "medium",
			want:          "max",
			levels:        []string{"low", "medium", "high"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			requests := make(chan string, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Reasoning struct {
						Effort string `json:"effort"`
					} `json:"reasoning"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					http.Error(w, "invalid request", http.StatusBadRequest)
					return
				}
				requests <- body.Reasoning.Effort
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(
					[]byte(`{"choices":[{"message":{"role":"assistant","content":"answer"},"finish_reason":"stop"}]}`),
				)
			}))
			t.Cleanup(server.Close)
			cfg := &config.Config{Model: "model", UnifiedConfig: &config.UnifiedConfig{
				Providers: map[string]config.ProviderEntry{
					"fixture": {Driver: "openrouter", BaseURL: server.URL, APIKey: "test-key"},
				},
				Models: []config.ModelEntry{
					{
						ID:            "model",
						Provider:      "fixture",
						DisplayName:   "Display",
						EffortLevels:  tc.levels,
						DefaultEffort: tc.defaultEffort,
						Reasoning: &config.ReasoningSpec{
							Supported: true,
							Efforts:   tc.allowlist,
							AnyEffort: len(tc.allowlist) == 0,
						},
					},
				},
			}}
			client, err := llm.NewClient(cfg)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, client.Close()) })
			in := BuildInput{
				Tree:    sessionwire.Tree{Models: testCatalog(cfg.UnifiedConfig)},
				ModelID: cfg.Model,
				Record: &sessionwire.SessionRecord{
					ID:             1,
					ReasoningLevel: tc.stored,
				},
			}
			facts := modelFacts(in.Tree.Models, in.ModelID, config.StoredEffort(in.Record.ReasoningLevel))
			client.SetReasoningLevel(facts.Effort)
			prompt := buildPrompt(in, registry.AgentTypeConfig{}, nil, facts).SystemPrompt()
			_, err = client.Chat(t.Context(), prompt, nil, nil)
			require.NoError(t, err)
			select {
			case effort := <-requests:
				assert.Equal(t, tc.want, effort)
				assert.Contains(t, prompt, "Display (model), effort "+effort+".")
			default:
				t.Fatal("no model request received")
			}
		})
	}
}

func TestBuildClientModelIdentity(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{UnifiedConfig: &config.UnifiedConfig{
		Providers: map[string]config.ProviderEntry{
			"fixture": {Driver: "openrouter", BaseURL: "http://127.0.0.1:1", APIKey: "test-key"},
		},
		Models: []config.ModelEntry{
			{
				ID:            "model",
				Provider:      "fixture",
				DisplayName:   "Display",
				EffortLevels:  []string{"low", "high"},
				DefaultEffort: "low",
			},
			{ID: "plain", Provider: "fixture"},
		},
	}}
	for _, tc := range []struct {
		model  string
		effort string
		want   string
	}{
		{
			model: "model",
			want:  "Display (model), effort low",
		},
		{
			model:  "model",
			effort: "high",
			want:   "Display (model), effort high",
		},
		{
			model:  "plain",
			effort: "medium",
			want:   "plain (plain)",
		},
	} {
		level, err := config.ResolveReasoningLevel(cfg.UnifiedConfig.Models, tc.model, tc.effort)
		require.NoError(t, err)
		facts := ModelFacts(testCatalog(cfg.UnifiedConfig), "build", tc.model, config.StoredEffort(level))
		assert.Contains(t, facts.PromptSection, "You are running on "+tc.want+".")
	}
}
