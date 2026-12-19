package configapply

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type registeredDocumentCase struct {
	document string
	provider string
}

func TestHide_ARegisteredValueInAnyPlace(t *testing.T) {
	for _, tc := range registeredDocuments() {
		t.Run(tc.document, func(t *testing.T) {
			t.Parallel()
			service, path := newDocumentService(t, tc.document, []string{"12345678", "1234"})
			hidden, err := service.Read()
			require.NoError(t, err)
			assert.NotContains(t, hidden, "12345678")
			result, err := service.Edit(t.Context(), 7, hidden)
			require.NoError(t, err)
			assert.Empty(t, result.Refusal)
			actual, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, tc.document, string(actual))
		})
	}
}

func TestEdit_RegisteredValuesStayHiddenInDuplicateIDRefusals(t *testing.T) {
	for _, tc := range registeredDocuments() {
		t.Run(tc.document, func(t *testing.T) {
			t.Parallel()
			service, _ := newDocumentService(t, tc.document, []string{"12345678", "1234"})
			model := "  - id: duplicate\n    provider: " + tc.provider + "\n"
			candidate := strings.Replace(
				tc.document,
				"  - id: example\n    provider: "+tc.provider+"\n",
				model+model,
				1,
			)
			hidden, _ := service.hide(candidate)
			result, err := service.Edit(t.Context(), 7, hidden)
			require.NoError(t, err)
			assert.Contains(t, result.Refusal, "duplicate model id")
			assert.NotContains(t, result.Refusal, "<secret:")
			assert.NotContains(t, result.Refusal, "12345678")
		})
	}
}

func TestRead_TypeErrorDoesNotSkipCredentialCheck(t *testing.T) {
	t.Parallel()
	document := validDocumentFixture + "managers:\n  - id: bot\n    bot_token: !!str unseen-secret\n    allowed_user_ids: [12345678]\n"
	service, _ := newDocumentService(t, document, []string{"12345678"})
	_, err := service.Read()
	require.ErrorContains(t, err, "managers.bot.bot_token")
	assert.NotContains(t, err.Error(), "unseen-secret")
}

func registeredDocuments() []registeredDocumentCase {
	document := strings.ReplaceAll(validDocumentFixture, "private-credential", "12345678")

	return []registeredDocumentCase{
		{
			document: document + "managers:\n  - id: bot\n    driver: telegram\n    enabled: false\n    bot_token: token\n    allowed_user_ids: [12345678]\n",
			provider: "work",
		},
		{
			document: document + "sandbox:\n  rules:\n    - deny: /tmp/12345678\n",
			provider: "work",
		},
		{
			document: document + "marketplaces:\n  - url: https://example.invalid/12345678,tail\n",
			provider: "work",
		},
		{
			document: strings.ReplaceAll(document, "work", "12345678"),
			provider: "12345678",
		},
		{
			document: document + "# api_key: 12345678-suffix\n",
			provider: "work",
		},
	}
}
