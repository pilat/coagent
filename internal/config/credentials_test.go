package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCredentials_StableSinksIncludeEmptyValues(t *testing.T) {
	t.Parallel()
	document := "providers:\n  a: {api_key: ''}\n  z: {api_key: last}\nmanagers:\n  - bot_token: token\n    id: bot\ntools:\n  search: {api_key: ''}\n"
	credentials, ok := ReadCredentials([]byte(document))
	require.True(t, ok)
	assert.Equal(t, []Credential{
		{Field: "providers.a.api_key"},
		{Field: "providers.z.api_key", Value: "last"},
		{Field: "managers.bot.bot_token", Value: "token"},
		{Field: "tools.search.api_key"},
	}, credentials)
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

func TestReadCredentials_CollectionIsOneCredential(t *testing.T) {
	t.Parallel()
	credentials, ok := ReadCredentials([]byte("api_key: [first-first, second-second]\n"))
	require.True(t, ok)
	require.Len(t, credentials, 1)
	assert.Equal(t, "api_key", credentials[0].Field)
	assert.Equal(t, "!!seq", credentials[0].Value)
}

func TestReadCredentials_OrdinaryAliasesAreNotFollowed(t *testing.T) {
	t.Parallel()
	document := "name: &name bot\nmanagers:\n  - bot_token: second-second\n    id: *name\nentry: &entry\n  api_key: first-first\n  again: *entry\ncopy: *entry\n"
	credentials, ok := ReadCredentials([]byte(document))
	require.True(t, ok)
	require.Len(t, credentials, 2)
	assert.Equal(t, "managers.bot.bot_token", credentials[0].Field)
	assert.Equal(t, "entry.api_key", credentials[1].Field)
}
