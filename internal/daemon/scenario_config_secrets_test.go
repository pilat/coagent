package daemon

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zapcore"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/tool"
)

const configDocumentFixture = `# api_key: comment-credential-123
providers:
    work:
        driver: anthropic
        api_key: ${WORK_API_KEY}
    quoted:
        driver: anthropic
        api_key: "quoted-credential-123"
    plain:
        driver: anthropic
        api_key: plain-credential-123
    short:
        driver: anthropic
        api_key: tiny
    registered:
        driver: anthropic
        api_key: registered-credential-123
models:
    - id: claude-sonnet-5
      provider: work
    - id: claude-opus-5
      provider: work
managers:
    - id: test
      driver: telegram
      enabled: false
      bot_token: literal-bot-token-123
      allowed_user_ids: [7]
marketplaces:
    - url: https://example.invalid/registered-credential-123/catalog
tools:
    search:
        provider: tavily
        api_key: literal-search-key-123
`

type configSecretScenario struct {
	*harness
	path     string
	mu       sync.Mutex
	requests []string
}

func TestScenario_ConfigReadShowsNoSecretValue(t *testing.T) {
	var logs bytes.Buffer
	logger.Init(logger.WithConsoleOutput(zapcore.Lock(zapcore.AddSync(&logs))))
	t.Cleanup(func() { logger.Init(logger.WithConsoleOutput(os.Stderr)) })
	s := newConfigSecretScenario(t, nil)
	collector := s.collect()
	id := s.ask("ready", "ready")
	s.reply(id, "/config inspect the configuration", "configuration inspected")
	collector.waitIdleAfter(id, "configuration inspected")
	messages := s.messages(id)
	read := lastToolResultContent(messages, tool.IDConfigRead)
	assert.Contains(t, read, "${WORK_API_KEY}")
	assert.Contains(t, read, "<secret:")
	stored, err := json.Marshal(messages)
	require.NoError(t, err)
	outputs, err := json.Marshal(s.outbox(id))
	require.NoError(t, err)
	events, err := json.Marshal(collector.snapshot())
	require.NoError(t, err)
	s.mu.Lock()
	requests := append([]string(nil), s.requests...)
	s.mu.Unlock()
	s.shutdown()
	requests = append(requests, string(stored), string(outputs), string(events), logs.String())
	for _, value := range []string{
		"comment-credential-123", "quoted-credential-123", "plain-credential-123", "tiny",
		"registered-credential-123", "literal-bot-token-123", "literal-search-key-123",
	} {
		for i, text := range requests {
			assert.NotContains(t, text, value, "secret reached observable boundary %d", i)
		}
	}
}

func TestScenario_ConfigWrittenBackUnchangedIsByteIdentical(t *testing.T) {
	s := newConfigSecretScenario(t, func(document string) string { return document })
	assertConfigSecretEdit(t, s, configDocumentFixture)
}

func TestScenario_ConfigEditKeepsTheKeysItDidNotTouch(t *testing.T) {
	s := newConfigSecretScenario(t, func(document string) string {
		return strings.Replace(document, "id: claude-sonnet-5", "id: claude-haiku-4-5", 1)
	})
	expected := strings.Replace(configDocumentFixture, "id: claude-sonnet-5", "id: claude-haiku-4-5", 1)
	assertConfigSecretEdit(t, s, expected)
}

func TestScenario_ConfigReadHidesAKeyTypedWhileTheServerRuns(t *testing.T) {
	s := newConfigSecretScenario(t, nil)
	document := strings.Replace(configDocumentFixture, "plain-credential-123", "typed-after-start-456", 1)
	require.NoError(t, os.WriteFile(s.path, []byte(document), 0o600))
	id := s.ask("ready", "ready")
	s.reply(id, "/config inspect the configuration", "configuration inspected")
	read := lastToolResultContent(s.messages(id), tool.IDConfigRead)
	assert.Contains(t, read, "<secret:")
	assert.NotContains(t, read, "typed-after-start-456")
}

func newConfigSecretScenario(t *testing.T, edit func(string) string) *configSecretScenario {
	t.Helper()
	dir := newApplyConfigDirWith(t, configDocumentFixture)
	s := &configSecretScenario{path: filepath.Join(dir, "config.yaml")}
	parsed, err := config.ParseAndResolve([]byte(configDocumentFixture), config.Secrets{
		"WORK_API_KEY": "sk-ant-work-0000000000",
	})
	require.NoError(t, err)
	s.harness = newHarness(t, harnessOptions{
		configure: func(cfg *config.Config) {
			cfg.SecretValues = config.SecretValues(nil, parsed)
		},
		applier: func(cfg *config.Config) *configapply.Service {
			return configapply.New(configops.New(s.path, filepath.Join(dir, "secrets")), cfg.SecretValues, nil)
		},
		observeRequest: func(request providerRequest) {
			encoded, marshalErr := json.Marshal(request)
			require.NoError(t, marshalErr)
			s.mu.Lock()
			s.requests = append(s.requests, string(encoded))
			s.mu.Unlock()
		},
		respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
			if !hasConfigInput(messages) {
				return textReply("ready")
			}
			if !hasToolResultFor(messages, tool.IDConfigRead) {
				return callReply("secret-config-read", tool.IDConfigRead, `{}`)
			}
			if edit == nil {
				return textReply("configuration inspected")
			}
			if !hasToolResultFor(messages, tool.IDConfigEdit) {
				document := edit(lastToolResultContent(messages, tool.IDConfigRead))
				return callReply("secret-config-edit", tool.IDConfigEdit, string(configEditArgs(document)))
			}
			return textReply("configuration replaced")
		},
	})
	return s
}

func assertConfigSecretEdit(t *testing.T, s *configSecretScenario, expected string) {
	t.Helper()
	id := s.ask("ready", "ready")
	s.reply(id, "/config keep the untouched credentials", "configuration replaced")
	assert.Contains(t, lastToolResultContent(s.messages(id), tool.IDConfigEdit), "Config applied")
	body, err := os.ReadFile(s.path)
	require.NoError(t, err)
	assert.Equal(t, expected, string(body))
	assert.Len(t, s.mgr.applier.Restart(), 1)
	s.mgr.applier.RestartIfApplied(id)
	assert.Len(t, s.mgr.applier.Restart(), 1)
}
