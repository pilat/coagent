package configapply

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestRead_QuotedKeyLikeTextCannotSkipCredentialCheck(t *testing.T) {
	t.Parallel()
	document := strings.Replace(
		validDocumentFixture,
		"api_key: private-credential",
		"api_key: !!str private-credential",
		1,
	)
	document = strings.Replace(document, "id: example", `id: "api_key: harmless"`, 1)
	service, _ := newDocumentService(t, document, nil)
	hidden, err := service.Read()
	assert.NotContains(t, hidden, "private-credential")
	require.ErrorContains(t, err, "providers.work.api_key")
	assert.Empty(t, hidden)
	assert.NotContains(t, err.Error(), "private-credential")
}

func TestRead_QuotedKeyLikeTextKeepsItsClosingQuote(t *testing.T) {
	t.Parallel()
	document := strings.Replace(validDocumentFixture, "id: example", `id: "api_key: harmless"`, 1)
	service, path := newDocumentService(t, document, nil)
	hidden, err := service.Read()
	require.NoError(t, err)
	assert.NotContains(t, hidden, "private-credential")
	assert.Contains(t, hidden, ">\"")
	result, err := service.Edit(t.Context(), 7, hidden)
	require.NoError(t, err)
	assert.Empty(t, result.Refusal)
	assert.NotEmpty(t, result.Summary)
	actual, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(actual), "harmless\"")
	assert.Equal(t, document, string(actual))
}

func TestRead_RefusesWhenHidingBreaksAParsedDocument(t *testing.T) {
	t.Parallel()
	document := strings.Replace(validDocumentFixture, "id: example", `id: "say \"api_key: harmless\" twice"`, 1)
	_, ok := config.ReadCredentials([]byte(document))
	require.True(t, ok)
	service, _ := newDocumentService(t, document, nil)
	hidden, _ := service.hide(document)
	_, ok = config.ReadCredentials([]byte(hidden))
	require.False(t, ok)
	hidden, err := service.Read()
	require.ErrorContains(t, err, "providers.work.api_key")
	assert.Empty(t, hidden)
	assert.NotContains(t, err.Error(), "private-credential")
}

func TestRead_RefusesAPartiallyHiddenUnquotedCredential(t *testing.T) {
	for _, value := range []string{`private'credential`, `private"credential`} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()
			document := strings.Replace(validDocumentFixture, "private-credential", value, 1)
			service, _ := newDocumentService(t, document, nil)
			hidden, err := service.Read()
			require.ErrorContains(t, err, "providers.work.api_key")
			assert.Empty(t, hidden)
			assert.NotContains(t, err.Error(), value)
		})
	}
}
