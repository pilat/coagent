package websearch

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTavilySearchProvider_HidesShortKeyInErrors(t *testing.T) {
	for _, body := range []string{
		`{"detail":{"error":"invalid API key: tiny"}}`,
		`{"ignored":"invalid API key: tiny"}`,
		`{"ignored":"` + strings.Repeat("x", 185) + `tiny"}`,
	} {
		t.Run(body, func(t *testing.T) {
			t.Parallel()
			fixtureValue := "tiny"
			srv := searchServer(t, http.StatusUnauthorized, body, nil)
			provider := newTestTavilyProvider(t, srv.URL)
			provider.apiKey = fixtureValue
			_, err := provider.Search(t.Context(), "query", 5)
			require.Error(t, err)
			assert.NotContains(t, err.Error(), fixtureValue)
			assert.Contains(t, err.Error(), "tavily: HTTP 401:")
			assert.Contains(t, err.Error(), "[RE")
		})
	}
}

func TestTavilySearchProvider_ShortKeyLeavesResultsUnchanged(t *testing.T) {
	t.Parallel()
	fixtureValue := "tiny"
	srv := searchServer(
		t,
		http.StatusOK,
		`{"results":[{"title":"tiny universe","url":"https://example.invalid/tiny","content":"tiny stars"}]}`,
		nil,
	)
	provider := newTestTavilyProvider(t, srv.URL)
	provider.apiKey = fixtureValue
	results, err := provider.Search(t.Context(), "query", 5)
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, "tiny universe", results[0].Title)
	assert.Equal(t, "https://example.invalid/tiny", results[0].URL)
	assert.Equal(t, "tiny stars", results[0].Snippet)
}
