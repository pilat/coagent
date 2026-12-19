package websearch

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

const (
	maxSearchResponseSize = 1024 * 1024
	// defaultSearchMaxResults mirrors config: both endpoints clamp to [1,10].
	defaultSearchMaxResults = 5
	maxSearchMaxResults     = 10
)

// Service keeps provider credentials and the configured result ceiling on the server.
type Service struct {
	search     func(ctx context.Context, query string, maxResults int) ([]sessionwire.SearchResult, error)
	maxResults int
	apiKey     string
}

// New keeps an inactive service available so direct calls are refused too.
func New(section config.SearchToolConfig, client *http.Client) *Service {
	s := &Service{
		maxResults: clampSearchResults(section.MaxResults),
		apiKey:     section.APIKey,
	}
	if !section.SearchActive() {
		return s
	}

	switch section.Provider {
	case config.SearchProviderTavily:
		s.search = (&tavilySearchProvider{
			client: client,
			apiKey: section.APIKey,
		}).Search
	case config.SearchProviderSearxng:
		s.search = (&searxngSearchProvider{
			client:  client,
			baseURL: section.BaseURL,
		}).Search
	}

	return s
}

// Search applies the configuration ceiling even when an agent bypasses its tool.
func (s *Service) Search(ctx context.Context, query string, maxResults int) ([]sessionwire.SearchResult, error) {
	if s.search == nil {
		return nil, ErrOff
	}

	if strings.TrimSpace(query) == "" {
		return nil, errors.New(sessionwire.SearchQueryRequiredText())
	}

	count := s.maxResults
	if maxResults > 0 {
		count = min(maxResults, count)
	}

	results, err := s.search(ctx, query, count)
	if err != nil {
		return nil, s.maskError(err)
	}

	return results[:min(len(results), count)], nil
}

// clampSearchResults bounds a configured or requested result count.
func clampSearchResults(n int) int {
	if n <= 0 {
		return defaultSearchMaxResults
	}

	return min(n, maxSearchMaxResults)
}
