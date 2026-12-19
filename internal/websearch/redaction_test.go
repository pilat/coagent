package websearch

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestSearch_MasksAKeyAtTheCutOfAnErrorBody(t *testing.T) {
	const secret = "server-search-secret-1234567890"

	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })

	for _, name := range []string{"tavily", "searxng"} {
		t.Run(name, func(t *testing.T) {
			body := `{"ignored":"` + strings.Repeat("x", 185) + secret + `"}`
			srv := searchServer(t, http.StatusInternalServerError, body, nil)
			var search func(context.Context, string, int) ([]sessionwire.SearchResult, error)
			if name == "tavily" {
				search = (&tavilySearchProvider{client: srv.Client(), apiKey: secret, endpoint: srv.URL}).Search
			} else {
				search = (&searxngSearchProvider{client: srv.Client(), baseURL: srv.URL}).Search
			}

			_, err := search(context.Background(), "query", 5)
			require.Error(t, err)
			assert.Contains(t, err.Error(), name+": HTTP 500:")
			assert.NotContains(t, err.Error(), secret)
			assert.NotContains(t, err.Error(), secret[:7])
			assert.Contains(t, err.Error(), "[RE")
		})
	}
}
