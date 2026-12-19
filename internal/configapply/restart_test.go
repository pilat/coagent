package configapply

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const editDocumentFixture = "providers:\n  work:\n    driver: anthropic\n    api_key: 12345678-8888\nmodels:\n  - id: example\n    provider: work\n"

var restartCases = []struct {
	name       string
	current    string
	candidate  string
	registered []string
}{
	{
		name:      "moved to base_url",
		candidate: "    base_url: https://example.invalid/<value>\n",
	},
	{
		name:      "kept in a plain comment",
		candidate: "# kept <value>\n",
	},
	{
		name:       "key replaced while a copy stays in a comment",
		current:    "# kept 12345678-8888\n",
		candidate:  "# kept <value>\n",
		registered: []string{"12345678-8888"},
	},
}

func TestEdit_RefusesCopiesThatBecomeVisibleAfterRestart(t *testing.T) {
	for _, tc := range restartCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			service, path := newDocumentService(t, editDocumentFixture+tc.current, tc.registered)
			hidden, err := service.Read()
			require.NoError(t, err)
			placeholder := placeholderPattern.FindString(hidden)
			candidate := strings.Replace(editDocumentFixture, "12345678-8888", "second-second", 1)
			extra := strings.ReplaceAll(tc.candidate, "<value>", placeholder)
			if strings.HasPrefix(extra, "    base_url:") {
				candidate = strings.Replace(
					candidate,
					"driver: anthropic",
					"driver: anthropic\n"+strings.TrimSuffix(extra, "\n"),
					1,
				)
			} else {
				candidate += extra
			}
			result, err := service.Edit(t.Context(), 7, candidate)
			require.NoError(t, err)
			assert.Contains(t, result.Refusal, "would become visible")
			assert.NotContains(t, result.Refusal, "12345678-8888")
			actual, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, editDocumentFixture+tc.current, string(actual))
		})
	}
}

func TestEdit_ShortValueMustStayInItsCredentialField(t *testing.T) {
	t.Parallel()
	current := strings.ReplaceAll(editDocumentFixture, "12345678-8888", "tiny")
	service, _ := newDocumentService(t, current, nil)
	hidden, err := service.Read()
	require.NoError(t, err)
	placeholder := placeholderPattern.FindString(hidden)
	candidate := strings.ReplaceAll(current, "tiny", "second-second")
	candidate = strings.Replace(
		candidate,
		"driver: anthropic",
		"driver: anthropic\n    base_url: https://example.invalid/"+placeholder,
		1,
	)
	result, err := service.Edit(t.Context(), 7, candidate)
	require.NoError(t, err)
	assert.Contains(t, result.Refusal, "would become visible")
}

func TestEdit_AllowedPlacementsRemainHiddenAfterRestart(t *testing.T) {
	for _, extra := range []string{
		"# copy <value>\n",
		"# disabled provider:\n#   api_key: <value>\n",
		"tools:\n  search:\n    provider: tavily\n    api_key: <value>\n",
	} {
		t.Run(extra, func(t *testing.T) {
			t.Parallel()
			service, path := newDocumentService(t, editDocumentFixture, nil)
			hidden, err := service.Read()
			require.NoError(t, err)
			placeholder := placeholderPattern.FindString(hidden)
			candidate := hidden
			if !strings.HasPrefix(extra, "# copy") {
				candidate = strings.Replace(candidate, placeholder, "second-second", 1)
			}
			candidate += strings.ReplaceAll(extra, "<value>", placeholder)
			result, err := service.Edit(t.Context(), 7, candidate)
			require.NoError(t, err)
			assert.Empty(t, result.Refusal)
			actual, err := os.ReadFile(path)
			require.NoError(t, err)
			next, _ := newDocumentService(t, string(actual), nil)
			read, err := next.Read()
			require.NoError(t, err)
			assert.NotContains(t, read, "12345678-8888")
		})
	}
}

func TestEdit_RegisteredBlockScalarRoundTrips(t *testing.T) {
	t.Parallel()
	document := strings.Replace(editDocumentFixture, "api_key: 12345678-8888", "api_key: |\n      12345678-8888", 1)
	service, path := newDocumentService(t, document, []string{"12345678-8888"})
	hidden, err := service.Read()
	require.NoError(t, err)
	result, err := service.Edit(t.Context(), 7, hidden)
	require.NoError(t, err)
	assert.Empty(t, result.Refusal)
	actual, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, document, string(actual))
}

func TestEdit_ShortPlainWordDoesNotCountAsARestoredCopy(t *testing.T) {
	t.Parallel()
	document := strings.ReplaceAll(editDocumentFixture, "12345678-8888", "tiny")
	service, _ := newDocumentService(t, document, nil)
	hidden, err := service.Read()
	require.NoError(t, err)
	hidden = strings.Replace(hidden, "id: example", "id: tiny-example", 1)
	result, err := service.Edit(t.Context(), 7, hidden)
	require.NoError(t, err)
	assert.Empty(t, result.Refusal)
}

func TestEdit_SecretsFileValueInAMarketplaceURLStaysHidden(t *testing.T) {
	t.Parallel()
	document := editDocumentFixture + "marketplaces:\n  - url: https://example.invalid/second-second\n"
	service, _ := newDocumentService(t, document, []string{"second-second"})
	service = New(service.ops, []string{"second-second"}, []string{"second-second"})
	hidden, err := service.Read()
	require.NoError(t, err)
	result, err := service.Edit(t.Context(), 7, hidden)
	require.NoError(t, err)
	assert.Empty(t, result.Refusal)
}

func TestEdit_PlainFragmentsAcrossAPlaceholderDoNotPermitExposure(t *testing.T) {
	t.Parallel()
	current := strings.ReplaceAll(editDocumentFixture, "12345678-8888", "tiny")
	service, _ := newDocumentService(t, current, nil)
	hidden, err := service.Read()
	require.NoError(t, err)
	placeholder := placeholderPattern.FindString(hidden)
	candidate := strings.ReplaceAll(current, "tiny", "second-second")
	candidate = strings.Replace(
		candidate,
		"driver: anthropic",
		"driver: anthropic\n    base_url: https://example.invalid/ti"+placeholder+"ny",
		1,
	)
	result, err := service.Edit(t.Context(), 7, candidate)
	require.NoError(t, err)
	assert.Contains(t, result.Refusal, "would become visible")
}

func TestEdit_RefusesAPartiallyHiddenRestoredValue(t *testing.T) {
	t.Parallel()
	current := strings.ReplaceAll(editDocumentFixture, "12345678-8888", `"first-first second-second"`)
	service, path := newDocumentService(t, current, nil)
	hidden, err := service.Read()
	require.NoError(t, err)
	placeholder := placeholderPattern.FindString(hidden)
	candidate := editDocumentFixture + "# api_key: " + placeholder + "\n"
	result, err := service.Edit(t.Context(), 7, candidate)
	require.NoError(t, err)
	assert.Contains(t, result.Refusal, "would become visible")
	assert.NotContains(t, result.Refusal, "first-first")
	assert.NotContains(t, result.Refusal, "second-second")
	actual, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, current, string(actual))
}

func TestEdit_PlaceholderInsideALongerCredentialStaysHidden(t *testing.T) {
	t.Parallel()
	service, path := newDocumentService(t, editDocumentFixture, nil)
	hidden, err := service.Read()
	require.NoError(t, err)
	placeholder := placeholderPattern.FindString(hidden)
	candidate := strings.ReplaceAll(hidden, placeholder, "first-first"+placeholder+"second-second")
	result, err := service.Edit(t.Context(), 7, candidate)
	require.NoError(t, err)
	assert.Empty(t, result.Refusal)
	actual, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(
		t,
		strings.ReplaceAll(editDocumentFixture, "12345678-8888", "first-first12345678-8888second-second"),
		string(actual),
	)
}
