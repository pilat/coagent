package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/logger"
)

func TestLoadStartupState_IgnoresRetiredSandboxConfigWithoutPrograms(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir())
	dir := filepath.Join(home, ".coagent")
	require.NoError(t, os.Mkdir(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"),
		[]byte("sandbox: {enabled: true, rules: [{deny: /srv/private}]}\n"), 0o600))
	state, err := loadStartupState(t.Context())
	require.NoError(t, err)
	require.NotNil(t, state.cfg.UnifiedConfig)
	assert.Equal(t, []string{"sandbox"}, state.cfg.UnifiedConfig.RemovedKeys)
}

func TestConfigStatus_WarnsOnceForRemovedKeys(t *testing.T) {
	parsed, err := config.ParseUnifiedConfig([]byte(`worktrees_root: ~/wt
sandbox: {projects: {/x: {rules: []}}, unknown: 1}
managers:
  - service_topic_name: old
    service_topic_icon_emoji_id: old
    session_topic_icon_emoji_id: old
  - service_topic_name: repeated
`))
	require.NoError(t, err)
	var output bytes.Buffer

	logger.Init(logger.WithConsoleOutput(&output))
	defer logger.Init(logger.WithConsoleOutput(os.Stderr))
	logConfigStatus(&config.Config{UnifiedConfig: parsed})
	assert.Equal(t, 1, strings.Count(output.String(), "removed configuration keys ignored"))
	for _, key := range parsed.RemovedKeys {
		assert.Equal(t, 1, strings.Count(output.String(), key))
	}
}

func TestConfigStatus_WarnsOnceThatManagersAreParked(t *testing.T) {
	parsed, err := config.ParseUnifiedConfig([]byte(
		"managers: [{id: first, driver: telegram}, {id: second, driver: telegram}]\n",
	))
	require.NoError(t, err)
	var output bytes.Buffer

	logger.Init(logger.WithConsoleOutput(&output))
	defer logger.Init(logger.WithConsoleOutput(os.Stderr))
	logConfigStatus(&config.Config{UnifiedConfig: parsed})
	assert.Equal(t, 1, strings.Count(output.String(), managersParked))
	assert.Contains(t, output.String(), "first")
	assert.Contains(t, output.String(), "second")
}

func TestConfigStatus_ParkedWarningRedactsRegisteredSecrets(t *testing.T) {
	cfg := parkedManagersConfig(t)
	var output bytes.Buffer

	logger.Init(logger.WithConsoleOutput(&output))
	defer logger.Init(logger.WithConsoleOutput(os.Stderr))
	logConfigStatus(cfg)

	assert.Equal(t, 1, strings.Count(output.String(), managersParked))
	assert.Contains(t, output.String(), "normal")

	for _, registered := range cfg.SecretValues {
		assert.NotContains(t, output.String(), registered)
	}
}

func TestConfigStatus_RollbackReportsOnlyTheRunningConfig(t *testing.T) {
	ops, pending := stagedStatusRollback(t)
	var output bytes.Buffer

	logger.Init(logger.WithConsoleOutput(&output))
	defer logger.Init(logger.WithConsoleOutput(os.Stderr))
	state, err := loadStartupState(t.Context())
	require.NoError(t, err)
	state, outcome, err := resolvePendingApply(t.Context(), ops, pending, state, errors.New("candidate boot rejected"))
	require.NoError(t, err)
	require.True(t, outcome.RolledBack)
	assert.NotContains(t, output.String(), "config loaded")
	assert.NotContains(t, output.String(), "removed configuration keys ignored")
	logConfigStatus(state.cfg)
	assert.Equal(t, 1, strings.Count(output.String(), "removed configuration keys ignored"))
	assert.Contains(t, output.String(), "original/image")
	assert.NotContains(t, output.String(), "candidate/image")
}

func TestLoadStartupState_KeepsConfigAfterCatalogRefusal(t *testing.T) {
	writeRefusedCatalogConfig(t)
	state, err := loadStartupState(t.Context())
	require.ErrorContains(t, err, "not present in its catalog")
	require.NotNil(t, state.cfg)
	assert.Equal(t, []string{"sandbox", "worktrees_root"}, state.cfg.UnifiedConfig.RemovedKeys)
}

func TestBootDaemon_CatalogRefusalNamesRemovedKeys(t *testing.T) {
	writeRefusedCatalogConfig(t)
	defer logger.Init(logger.WithConsoleOutput(os.Stderr))
	var code int
	output := captureStatusStderr(t, func() { code = bootDaemon(t.Context()) })
	assert.Equal(t, exitError, code)
	assert.Equal(t, 1, strings.Count(output, "removed configuration keys ignored"))
	assert.Contains(t, output, "worktrees_root")
	assert.Contains(t, output, "sandbox")
	require.Contains(t, output, "model catalog:")
	assert.Contains(t, output, "not present in its catalog")
	assert.Less(t, strings.Index(output, "removed configuration keys ignored"), strings.Index(output, "model catalog:"))
}

func writeRefusedCatalogConfig(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	catalog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"other/model","name":"Other","context_length":10000}]}`))
	}))
	t.Cleanup(catalog.Close)
	dir := filepath.Join(os.Getenv("HOME"), ".coagent")
	require.NoError(t, os.Mkdir(dir, 0o700))
	body := fmt.Sprintf(`sandbox: {enabled: true}
worktrees_root: ~/old-worktrees
providers:
  test:
    driver: openrouter
    api_key: test-key
    base_url: %s
models:
  - id: missing/model
    provider: test
`, catalog.URL)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(body), 0o600))
}

func stagedStatusRollback(t *testing.T) (configops.Service, configops.Pending) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".coagent")
	require.NoError(t, os.Mkdir(dir, 0o700))
	original := "sandbox: {enabled: true}\nbox: {image: original/image}\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(original), 0o600))
	ops, err := newConfigOps()
	require.NoError(t, err)
	staged, verdict := ops.StageEdit([]byte(strings.Replace(original, "original/image", "candidate/image", 1)))
	require.True(t, verdict.Applied, verdict.Reason())
	require.True(t, ops.Commit(staged, configops.Pending{}).Applied)
	pending, err := ops.LoadPending()
	require.NoError(t, err)
	require.NotNil(t, pending)
	return ops, *pending
}

func parkedManagersConfig(t *testing.T) *config.Config {
	t.Helper()

	value := strings.Repeat("orchard", 2)
	driverValue := strings.Repeat("meadow", 2)
	parsed, err := config.ParseAndResolve([]byte(fmt.Sprintf(
		`managers:
  - {id: %s, driver: telegram, enabled: true, bot_token: %s}
  - {id: other, driver: %s, enabled: true, bot_token: %s}
  - {id: normal, driver: telegram, enabled: true}
  - {id: retired, driver: other, enabled: true}
  - {id: empty, enabled: true}
`, value, value, driverValue, driverValue,
	)), nil)
	require.NoError(t, err)

	cfg := &config.Config{
		UnifiedConfig: parsed,
		SecretValues:  config.SecretValues(nil, parsed),
	}
	require.ElementsMatch(t, []string{value, driverValue}, cfg.SecretValues)
	logger.SetRedactedValues(cfg.SecretValues)
	t.Cleanup(func() { logger.SetRedactedValues(nil) })

	return cfg
}
