package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCredentials_StableSinksIncludeEmptyValues(t *testing.T) {
	t.Parallel()
	cfg := &UnifiedConfig{
		Providers: map[string]ProviderEntry{"z": {APIKey: "last"}, "a": {}},
		Managers:  []ManagerEntry{{ID: "bot", BotToken: "token"}},
	}
	assert.Equal(t, []Credential{
		{Field: "providers.a.api_key"},
		{Field: "providers.z.api_key", Value: "last"},
		{Field: "managers.bot.bot_token", Value: "token"},
		{Field: "tools.search.api_key"},
	}, cfg.Credentials())
}

func TestOnlyReferences_DoesNotTreatLiteralPrefixesAsReferences(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"", "${FIRST}", "${FIRST}${SECOND}"} {
		assert.True(t, OnlyReferences(value), value)
	}
	for _, value := range []string{"prefix${FIRST}", "$FIRST", "${1FIRST}", " ${FIRST}"} {
		assert.False(t, OnlyReferences(value), value)
	}
}
