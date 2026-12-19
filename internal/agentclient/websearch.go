package agentclient

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

// SearchWeb sends the query without acquiring provider credentials on the agent.
func (c *Client) SearchWeb(
	ctx context.Context,
	sessionID int64,
	query string,
	maxResults int,
) ([]sessionwire.SearchResult, error) {
	response, err := c.search.WebSearch(ctx, &agentv1.WebSearchRequest{
		SessionId:  sessionID,
		Query:      query,
		MaxResults: int64(maxResults),
	})
	if err != nil {
		return nil, restoreError(err)
	}

	var results []sessionwire.SearchResult

	for _, result := range response.GetResults() {
		results = append(results, sessionwire.SearchResult{
			Title:   result.GetTitle(),
			URL:     result.GetUrl(),
			Snippet: result.GetSnippet(),
		})
	}

	return results, nil
}
