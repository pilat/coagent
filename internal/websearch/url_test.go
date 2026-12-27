package websearch

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestSearxng_ForbiddenHidesURLPassword(t *testing.T) {
	for _, value := range []string{"12345678-8888", "tiny", ""} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()
			srv := searchServer(t, http.StatusForbidden, "forbidden", nil)
			address := srv.URL
			if value != "" {
				address = strings.Replace(address, "://", "://user:"+value+"@", 1)
			}
			provider := &searxngSearchProvider{
				client:  srv.Client(),
				baseURL: address,
			}
			_, err := provider.Search(t.Context(), "query", 5)
			require.Error(t, err)
			if value != "" {
				assert.NotContains(t, err.Error(), value)
			} else {
				assert.Contains(t, err.Error(), "(instance: "+address+")")
			}
		})
	}
}

func TestSearxng_PasswordlessErrorKeepsTheOriginalURLSpelling(t *testing.T) {
	t.Parallel()
	srv := searchServer(t, http.StatusForbidden, "forbidden", nil)
	address := strings.Replace(srv.URL, "://", "://user%41@", 1)
	provider := &searxngSearchProvider{
		client:  srv.Client(),
		baseURL: address,
	}
	_, err := provider.Search(t.Context(), "query", 5)
	require.ErrorContains(t, err, "(instance: "+address+")")
}

func TestSearch_InvalidURLHidesItsPasswordAndAddress(t *testing.T) {
	t.Parallel()
	address := strings.Replace("https://example.invalid", "://", "://user:tiny%@", 1)
	service := New(config.SearchToolConfig{
		Provider: config.SearchProviderSearxng,
		BaseURL:  address,
	}, http.DefaultClient)
	_, err := service.Search(t.Context(), "query", 5)
	require.ErrorContains(t, err, "invalid URL escape")
	assert.NotContains(t, err.Error(), "tiny%")
	assert.NotContains(t, err.Error(), address)
}
