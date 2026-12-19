package configapply

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRead_AliasedCredentialKeyIsChecked(t *testing.T) {
	t.Parallel()
	document := "models:\n  - id: &field api_key\n    provider: work\nproviders:\n  work:\n    driver: anthropic\n    ? *field\n    : !!str second-second\n"
	service, _ := newDocumentService(t, document, nil)
	hidden, err := service.Read()
	require.ErrorContains(t, err, "api_key")
	assert.Empty(t, hidden)
	assert.NotContains(t, err.Error(), "second-second")
}

func TestEdit_CustomTaggedDecoderExcerptIsHidden(t *testing.T) {
	t.Parallel()
	service, _ := newDocumentService(t, editDocumentFixture, nil)
	hidden, err := service.Read()
	require.NoError(t, err)
	hidden += "    timeout_sec: !example x" + placeholderPattern.FindString(hidden) + "\n"
	result, err := service.Edit(t.Context(), 7, hidden)
	require.NoError(t, err)
	assert.Contains(t, result.Refusal, "`[REDACTED]`")
	assert.NotContains(t, result.Refusal, "x123456")
}

func TestRead_URLPasswordsAcceptValidUserinfoCharacters(t *testing.T) {
	for _, value := range []string{"12345678'8888", "12345678@8888"} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()
			document := editDocumentFixture + "marketplaces:\n  - url: \"https://user:" + value + "@example.invalid/\"\n"
			service, _ := newDocumentService(t, document, nil)
			hidden, err := service.Read()
			require.NoError(t, err)
			assert.NotContains(t, hidden, value)
			assert.NotContains(t, hidden, "8888")
		})
	}
}

func TestRead_URLPasswordWithAnEmailUserIsHidden(t *testing.T) {
	t.Parallel()
	document := editDocumentFixture + "marketplaces:\n  - url: https://user@example.invalid:second-second@registry.invalid/\n"
	service, _ := newDocumentService(t, document, nil)
	hidden, err := service.Read()
	require.NoError(t, err)
	assert.NotContains(t, hidden, "second-second")
}
