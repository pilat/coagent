package sessionwire

// SearchResult is one SERP-style hit, normalized across providers.
type SearchResult struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}

// SearchQueryRequiredText keeps direct calls and tool validation identical.
func SearchQueryRequiredText() string {
	return "query is required"
}
