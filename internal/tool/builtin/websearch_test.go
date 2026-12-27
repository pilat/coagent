package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

// stubSearchProvider records the last Search call for tool-level tests.
type stubSearchProvider struct {
	results []sessionwire.SearchResult
	err     error
	gotMax  int
	query   string
}

func (s *stubSearchProvider) SearchWeb(
	_ context.Context,
	_ int64,
	query string,
	maxResults int,
) ([]sessionwire.SearchResult, error) {
	s.gotMax = maxResults
	s.query = query

	return s.results, s.err
}

func TestWebSearchTool_HappyPathAndMetadata(t *testing.T) {
	t.Parallel()

	provider := &stubSearchProvider{results: []sessionwire.SearchResult{
		{Title: "First", URL: "https://a.example.com", Snippet: "first snippet"},
		{URL: "https://b.example.com", Snippet: "second snippet\nwith newline"},
	}}
	tl := NewWebSearchTool(provider, 5)

	require.True(t, tl.ParallelSafe())
	assert.Equal(t, "websearch", tl.ID())

	result, err := tl.Execute(t.Context(), json.RawMessage(`{"query":"test"}`))
	require.NoError(t, err)
	assert.Equal(t, "test", result.Title)
	assert.Equal(t, false, result.Metadata[metaKeyTruncated])
	assert.Equal(t, 2, result.Metadata["result_count"])
	assert.Contains(t, result.Output, "1. First")
	assert.Contains(t, result.Output, "https://a.example.com")
	assert.Contains(t, result.Output, "second snippet with newline")
	assert.Equal(t, 0, provider.gotMax)
	assert.True(t, result.Untrusted, "search snippets are external data")
}

// The empty-results response is still a provider answer: it keeps the bit so
// the model sees the same external framing across result states.
func TestWebSearchTool_EmptyResultResponseCarriesProvenance(t *testing.T) {
	t.Parallel()

	tl := NewWebSearchTool(&stubSearchProvider{results: []sessionwire.SearchResult{}}, 5)

	result, err := tl.Execute(t.Context(), json.RawMessage(`{"query":"q"}`))
	require.NoError(t, err)

	assert.Equal(t, "No results found.", result.Output)
	assert.True(t, result.Untrusted)
}

func TestWebSearchTool_EmptyAndInvalid(t *testing.T) {
	t.Parallel()

	tl := NewWebSearchTool(&stubSearchProvider{}, 5)

	_, err := tl.Execute(t.Context(), json.RawMessage(`{"query":"  "}`))
	require.Error(t, err)
	require.ErrorContains(t, err, "query is required")

	_, err = tl.Execute(t.Context(), json.RawMessage(`not json`))
	require.Error(t, err)
	assert.ErrorContains(t, err, "invalid parameters")
}

func TestWebSearchTool_ProviderErrorPassthrough(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("tavily: HTTP 500: boom")
	tl := NewWebSearchTool(&stubSearchProvider{err: wantErr}, 5)

	_, err := tl.Execute(t.Context(), json.RawMessage(`{"query":"q"}`))
	require.ErrorIs(t, err, wantErr)
}

func TestWebSearchTool_TruncatesLargeOutput(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("x", 12000)
	provider := &stubSearchProvider{results: []sessionwire.SearchResult{
		{Title: "a", URL: "https://a", Snippet: long},
		{Title: "b", URL: "https://b", Snippet: long},
	}}
	tl := NewWebSearchTool(provider, 5)

	result, err := tl.Execute(t.Context(), json.RawMessage(`{"query":"q"}`))
	require.NoError(t, err)
	assert.Equal(t, true, result.Metadata[metaKeyTruncated])
	assert.Less(t, len(result.Output), len(long)*2)
}

func TestWebSearchTool_PassesTheRequestedLimitToTheServer(t *testing.T) {
	t.Parallel()

	for _, count := range []int{50, 2, 0, -3} {
		provider := &stubSearchProvider{}
		tl := NewWebSearchTool(provider, 7)
		params, err := json.Marshal(webSearchParams{Query: "query", MaxResults: count})
		require.NoError(t, err)
		_, err = tl.Execute(t.Context(), params)
		require.NoError(t, err)
		assert.Equal(t, max(0, count), provider.gotMax)
	}
}

var _ tool.Tool = (*webSearchTool)(nil)
