package agentserver

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
)

// WebSearch checks tree membership before using the server's provider credentials.
func (s *Server) WebSearch(
	ctx context.Context,
	request *agentv1.WebSearchRequest,
) (*agentv1.WebSearchResponse, error) {
	if _, _, err := s.caller(ctx, request.GetSessionId()); err != nil {
		return nil, err
	}

	results, err := s.search.Search(ctx, request.GetQuery(), int(request.GetMaxResults()))
	if err != nil {
		return nil, maskedCallError(err)
	}

	response := &agentv1.WebSearchResponse{}

	for _, result := range results {
		response.Results = append(response.Results, &agentv1.SearchResult{
			Title:   result.Title,
			Url:     result.URL,
			Snippet: result.Snippet,
		})
	}

	return response, nil
}
