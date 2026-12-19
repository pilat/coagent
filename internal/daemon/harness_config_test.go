package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/llm"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
	"github.com/pilat/coagent/internal/websearch"
)

func newApplyDaemonWith(
	t *testing.T,
	dbPath, configDir string,
	respond func(system string, msgs []llmwire.Message) *llmwire.Response,
) *applyDaemon {
	t.Helper()
	ops := configops.New(filepath.Join(configDir, "config.yaml"), filepath.Join(configDir, "secrets"))
	h := newHarness(t, harnessOptions{
		dbPath:  dbPath,
		respond: respond,
		applier: func(cfg *config.Config) *configapply.Service { return configapply.New(ops, cfg.SecretValues, nil) },
	})
	return &applyDaemon{harness: h, ops: ops, restarts: h.mgr.applier.Restart()}
}

func newGatingHarness(
	t *testing.T,
	agents map[string]string,
	respond func(string, []llmwire.Message) *llmwire.Response,
) *gatingHarness {
	t.Helper()
	rec := &schemaRecorder{names: make(map[int64]map[string]bool)}
	h := newHarness(
		t,
		harnessOptions{
			configure: func(cfg *config.Config) { writeProjectAgents(t, cfg.WorkDir, agents) },
			clientFor: func(*config.Config) (llm.Client, error) {
				return &recordingLLM{respond: respond, rec: rec}, nil
			},
			applier: func(cfg *config.Config) *configapply.Service {
				return configapply.New(newTestConfigOps(t, t.TempDir()), cfg.SecretValues, nil)
			},
		},
	)
	return &gatingHarness{harness: h, schemas: rec}
}

// Root config tools require a real mutation layer backed by temporary files.
func newTestConfigOps(t *testing.T, dir string) configops.Service {
	t.Helper()
	configPath := filepath.Join(dir, "config.yaml")
	secretsPath := filepath.Join(dir, "secrets")
	require.NoError(t, os.WriteFile(configPath, []byte(toolConfig), 0o600))
	require.NoError(t, os.WriteFile(secretsPath, []byte(toolSecrets), 0o600))
	return configops.New(configPath, secretsPath)
}

func newConfigHarness(t *testing.T) *configHarness {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	secretsPath := filepath.Join(dir, "secrets")
	require.NoError(t, os.WriteFile(configPath, []byte(toolConfig), 0o600))
	require.NoError(t, os.WriteFile(secretsPath, []byte(toolSecrets), 0o600))
	return newConfigHarnessAt(t, dir)
}

func newConfigHarnessAt(t *testing.T, dir string) *configHarness {
	t.Helper()
	configPath := filepath.Join(dir, "config.yaml")
	secretsPath := filepath.Join(dir, "secrets")
	factory := &mockFactory{}
	base := newHarness(t, harnessOptions{
		dbPath:    filepath.Join(dir, "test.db"),
		configure: withTestModels,
		clientFor: factory.client,
		applier: func(cfg *config.Config) *configapply.Service {
			return configapply.New(configops.New(configPath, secretsPath), cfg.SecretValues, nil)
		},
	})
	h := &configHarness{harness: base, config: configPath}
	mgr, store := base.mgr, base.store
	sessions, ok := mgr.store.(*sessionstore.Store)
	require.True(t, ok)
	h.sessions = sessions
	projectID, err := store.GetOrCreateProject(context.Background(), t.TempDir())
	require.NoError(t, err)
	h.projectID = projectID
	h.mgr = mgr
	h.sessionID = h.liveSession(t)
	agent := mgr.agents.open(h.session(h.sessionID))
	h.tools = map[string]tool.Tool{tool.IDConfigEdit: builtin.NewConfigEdit(h.sessionID, agent)}
	return h
}

func newRegistryPromptHarness(
	t *testing.T,
	respond func(string, []llmwire.Message) *llmwire.Response,
) *registryPromptHarness {
	t.Helper()
	recorder := &activationSchemas{byID: make(map[int64][][]string)}
	prompts := newPromptRecorder()
	h := newHarness(t, harnessOptions{respond: respond, applier: func(cfg *config.Config) *configapply.Service {
		return configapply.New(newTestConfigOps(t, t.TempDir()), cfg.SecretValues, nil)
	}, observeRequest: func(request providerRequest) {
		id := request.SessionID
		if index := strings.LastIndex(id, ":"); index >= 0 {
			id = id[index+1:]
		}
		sessionID, _ := strconv.ParseInt(id, 10, 64)
		prompts.record(strconv.FormatInt(sessionID, 10), providerSystemText(request))
		var schemas []llmwire.ToolSchema
		for _, entry := range request.Tools {
			schemas = append(schemas, entry.Function)
		}
		recorder.record(sessionID, schemas)
	}})
	return &registryPromptHarness{harness: h, schemas: recorder, prompts: prompts}
}

func newHarnessSearch(cfg *config.Config) *websearch.Service {
	var section config.SearchToolConfig
	if cfg.UnifiedConfig != nil {
		section = cfg.UnifiedConfig.Tools.Search
	}
	return websearch.New(section, builtin.NewRestrictedClient())
}

func newHarnessApplier(cfg *config.Config, factory func(*config.Config) *configapply.Service) *configapply.Service {
	if factory != nil {
		return factory(cfg)
	}
	ops := configops.New(filepath.Join(cfg.WorkDir, "config.yaml"), filepath.Join(cfg.WorkDir, "secrets"))
	return configapply.New(ops, cfg.SecretValues, nil)
}
