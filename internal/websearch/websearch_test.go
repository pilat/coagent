package websearch

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

type recordingProvider struct {
	results []sessionwire.SearchResult
	gotMax  int
}

func (p *recordingProvider) Search(_ context.Context, _ string, maxResults int) ([]sessionwire.SearchResult, error) {
	p.gotMax = maxResults

	return p.results, nil
}

func TestWebSearchTool_PerCallMaxResultsNeverWidens(t *testing.T) {
	t.Parallel()

	provider := &recordingProvider{results: []sessionwire.SearchResult{}}
	service := &Service{search: provider.Search, maxResults: 3}

	_, err := service.Search(t.Context(), "q", 50)
	require.NoError(t, err)
	assert.Equal(t, 3, provider.gotMax, "a call narrows the ceiling, never widens it")
}

func TestSearch_NeverReturnsMoreThanConfigured(t *testing.T) {
	for _, tc := range []struct {
		name       string
		configured int
		requested  int
		want       int
	}{
		{
			name:       "nothing configured or requested",
			configured: 0,
			requested:  0,
			want:       5,
		},
		{
			name:       "nothing requested",
			configured: 7,
			requested:  0,
			want:       7,
		},
		{
			name:       "more requested",
			configured: 3,
			requested:  50,
			want:       3,
		},
		{
			name:       "fewer requested",
			configured: 7,
			requested:  2,
			want:       2,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			provider := &recordingProvider{results: make([]sessionwire.SearchResult, 20)}
			section := config.SearchToolConfig{
				Provider:   config.SearchProviderTavily,
				MaxResults: tc.configured,
			}
			service := New(section, http.DefaultClient)
			service.search = provider.Search
			results, err := service.Search(t.Context(), "query", tc.requested)
			require.NoError(t, err)
			assert.Equal(t, tc.want, provider.gotMax)
			assert.Len(t, results, tc.want, "an oversized provider answer must be cut too")
		})
	}
}

func TestSearch_ConfiguredResultDefaultsAndCeiling(t *testing.T) {
	for _, tc := range []struct {
		name       string
		configured int
		want       int
	}{
		{
			name:       "configured default",
			configured: 0,
			want:       5,
		},
		{
			name:       "hard maximum",
			configured: 50,
			want:       10,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			provider := &recordingProvider{results: make([]sessionwire.SearchResult, 20)}
			section := config.SearchToolConfig{
				Provider:   config.SearchProviderTavily,
				MaxResults: tc.configured,
			}
			service := New(section, http.DefaultClient)
			service.search = provider.Search
			results, err := service.Search(t.Context(), "query", 20)
			require.NoError(t, err)
			assert.Equal(t, tc.want, provider.gotMax)
			assert.Len(t, results, tc.want)
		})
	}
}

func TestSearch_OffRefusesWithoutARequest(t *testing.T) {
	for _, section := range []config.SearchToolConfig{
		{},
		{Provider: config.SearchProviderTavily, Enabled: new(false)},
	} {
		t.Run(section.Provider, func(t *testing.T) {
			t.Parallel()

			client := &http.Client{Transport: rejectingTransport{t: t}}
			service := New(section, client)
			_, err := service.Search(t.Context(), "query", 50)
			require.ErrorIs(t, err, ErrOff)
		})
	}
}

func TestSearch_EmptyQueryRefusesWithoutARequest(t *testing.T) {
	t.Parallel()

	client := &http.Client{Transport: rejectingTransport{t: t}}
	service := New(config.SearchToolConfig{Provider: config.SearchProviderTavily}, client)
	_, err := service.Search(t.Context(), " \n\t", 0)
	require.EqualError(t, err, sessionwire.SearchQueryRequiredText())
}

type rejectingTransport struct {
	t *testing.T
}

func (r rejectingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	r.t.Fatal("refused search reached its provider")

	return nil, nil
}
