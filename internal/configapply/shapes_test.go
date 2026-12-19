package configapply

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var credentialShapes = []string{
	"providers:\n  work:\n    driver: anthropic\n    driver: anthropic\n    api_key: &k 12345678-8888\n",
	"providers:\n  work:\n    api_key: !!str 12345678-8888\nmodels: []\nmodels: []\n",
	"models: []\n---\nproviders:\n  work:\n    api_key: |\n      12345678-8888\n",
	"providers:\n  - api_key: &k 12345678-8888\n",
	"api_key:\n  - !!str 12345678-8888\n",
	"other: &k 12345678-8888\napi_key: *k\n",
	"providers:\n  work:\n    api_key:\n      - !!str 12345678-8888\n",
	"? {api_key: !!str second-second}\n: ignored\n",
	"root: &root\n  api_key: *root\n  other: !!str second-second\n",
	"field: &field api_key\n? *field\n: !!str 12345678-8888\n",
}

func TestRead_RefusesCredentialsAcrossDocumentShapes(t *testing.T) {
	for _, document := range credentialShapes {
		t.Run(document, func(t *testing.T) {
			t.Parallel()
			service, _ := newDocumentService(t, document, nil)
			hidden, err := service.Read()
			require.ErrorContains(t, err, "api_key")
			assert.Empty(t, hidden)
			assert.NotContains(t, err.Error(), "12345678-8888")
			assert.NotContains(t, err.Error(), "second-second")
		})
	}
}

func TestRead_RegisteredSectionNameCannotHideACredential(t *testing.T) {
	t.Parallel()
	service, _ := newDocumentService(
		t,
		"providers:\n  work:\n    api_key: !!str 12345678-8888\n",
		[]string{"providers"},
	)
	hidden, err := service.Read()
	require.ErrorContains(t, err, "api_key")
	assert.Empty(t, hidden)
	assert.NotContains(t, err.Error(), "12345678-8888")
}

func TestRead_RegisteredCredentialKeyCannotBlindTheCheck(t *testing.T) {
	t.Parallel()
	service, _ := newDocumentService(
		t,
		"managers:\n  - id: work\n    bot_token: !!str second-second\n",
		[]string{"bot_token"},
	)
	hidden, err := service.Read()
	require.ErrorContains(t, err, "managers.work.bot_token")
	assert.Empty(t, hidden)
	assert.NotContains(t, err.Error(), "second-second")
}

func TestRead_RefusalHidesACredentialInItsFieldName(t *testing.T) {
	t.Parallel()
	service, _ := newDocumentService(t, "providers:\n  second-second:\n    api_key: !!str second-second\n", nil)
	hidden, err := service.Read()
	require.ErrorContains(t, err, "api_key")
	assert.Empty(t, hidden)
	assert.NotContains(t, err.Error(), "second-second")
}
