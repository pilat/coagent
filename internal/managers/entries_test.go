package managers

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/localapi"
)

var (
	_ Connector               = (*localapi.InProcess)(nil)
	_ localapi.ManagerRuntime = (*Runtime)(nil)
)

func TestNewRuntime_ValidTelegramWithDefaults(t *testing.T) {
	document := `
providers:
  openai:
    driver: openai
    api_key: sample
managers:
  - id: telegram-main
    driver: telegram
    enabled: true
    bot_token: sample
    allowed_user_ids: [123]
    whisper:
      provider: openai
      model: whisper-1
`

	cfg, err := loadEntries(t, document)
	require.NoError(t, err)
	require.Len(t, cfg.Managers, 1)

	m := cfg.Managers[0]
	require.NotNil(t, m.Enabled)
	assert.True(t, *m.Enabled)
	assert.Equal(t, defaultTelegramSendChunkDelayMS, m.SendChunkDelayMS)
	assert.Equal(t, defaultTelegramPollTimeoutSec, m.PollTimeoutSec)
}

func TestNewRuntime_RequiresOnePositiveAllowedUser(t *testing.T) {
	for _, tt := range []struct {
		name  string
		users string
	}{
		{name: "missing"},
		{name: "empty", users: "allowed_user_ids: []"},
		{name: "multiple", users: "allowed_user_ids: [7, 8]"},
		{name: "duplicate", users: "allowed_user_ids: [7, 7]"},
		{name: "zero", users: "allowed_user_ids: [0]"},
		{name: "negative", users: "allowed_user_ids: [-7]"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			document := `managers:
  - id: telegram-main
    driver: telegram
    enabled: true
    bot_token: sample
    ` + tt.users + "\n"
			_, err := loadEntries(t, document)
			require.EqualError(t, err,
				`manager "telegram-main" (driver: telegram) requires exactly one positive "allowed_user_ids" entry`)
		})
	}
}

func TestNewRuntime_PollTimeoutRejectsDurationOverflow(t *testing.T) {
	document := `providers:
  ant:
    driver: anthropic
    api_key: sample
managers:
  - id: tg
    driver: telegram
    enabled: true
    bot_token: sample
    allowed_user_ids: [7]
    poll_timeout_sec: 9223372022
`
	_, err := loadEntries(t, document)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "overflows time.Duration")
}

func TestNewRuntime_MissingEnabled(t *testing.T) {
	document := `
managers:
  - id: telegram-main
    driver: telegram
    bot_token: sample
    allowed_user_ids: [123]
`

	_, err := loadEntries(t, document)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `requires "enabled"`)
}

func TestNewRuntime_MissingTelegramFields(t *testing.T) {
	document := `
managers:
  - id: telegram-main
    driver: telegram
    enabled: true
    allowed_user_ids: [123]
`

	_, err := loadEntries(t, document)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `requires "bot_token"`)
}

func TestNewRuntime_UnknownDriver(t *testing.T) {
	document := `
managers:
  - id: manager-x
    driver: slack
    enabled: true
`

	_, err := loadEntries(t, document)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown driver "slack"`)
}

func TestNewRuntime_DuplicateIDs(t *testing.T) {
	document := `
managers:
  - id: telegram-main
    driver: telegram
    enabled: true
    bot_token: sample
    allowed_user_ids: [123]
  - id: telegram-main
    driver: telegram
    enabled: true
    bot_token: another
    allowed_user_ids: [456]
`

	_, err := loadEntries(t, document)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `duplicate manager id "telegram-main"`)
}

func TestNewRuntime_WhisperUnknownProvider(t *testing.T) {
	document := `
providers:
  openai:
    driver: openai
    api_key: sample
managers:
  - id: telegram-main
    driver: telegram
    enabled: true
    bot_token: sample
    allowed_user_ids: [123]
    whisper:
      provider: does-not-exist
      model: whisper-1
`

	_, err := loadEntries(t, document)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `whisper references unknown provider "does-not-exist"`)
}

func loadEntries(t *testing.T, document string) (*config.UnifiedConfig, error) {
	t.Helper()

	cfg, err := config.ParseAndResolve([]byte(document), nil)
	require.NoError(t, err)

	_, err = NewRuntime(&config.Config{UnifiedConfig: cfg}, nil)

	return cfg, err
}
