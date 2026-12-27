package websearch

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestSearch_RedirectFailureHidesTheShortKey(t *testing.T) {
	t.Parallel()
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, closed.URL+"/?key=tiny", http.StatusFound)
	}))
	t.Cleanup(provider.Close)
	service := New(searchSection("tiny"), provider.Client())
	adapter := &tavilySearchProvider{
		client:   provider.Client(),
		apiKey:   "tiny",
		endpoint: provider.URL,
	}
	service.search = adapter.Search
	_, err := service.Search(t.Context(), "query", 5)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "tiny")
	assert.Contains(t, err.Error(), "[REDACTED]")
}

func TestSearch_MaskingKeepsCancellationIdentity(t *testing.T) {
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		t.Run(cause.Error(), func(t *testing.T) {
			t.Parallel()
			service := New(searchSection("tiny"), http.DefaultClient)
			service.search = func(context.Context, string, int) ([]sessionwire.SearchResult, error) {
				return nil, fmt.Errorf("tiny: %w", cause)
			}
			_, err := service.Search(t.Context(), "query", 5)
			require.ErrorIs(t, err, cause)
			assert.NotContains(t, err.Error(), "tiny")
			assert.NotErrorIs(t, err, ErrOff)
		})
	}
}

func TestSearch_FixedRefusalsKeepTheirText(t *testing.T) {
	t.Parallel()
	service := New(config.SearchToolConfig{APIKey: "off"}, http.DefaultClient)
	_, err := service.Search(t.Context(), "query", 5)
	require.EqualError(t, err, ErrOff.Error())
	service = New(searchSection("query"), http.DefaultClient)
	_, err = service.Search(t.Context(), "", 5)
	require.EqualError(t, err, sessionwire.SearchQueryRequiredText())
}

func searchSection(value string) config.SearchToolConfig {
	return config.SearchToolConfig{
		Provider: config.SearchProviderTavily,
		APIKey:   value,
	}
}
