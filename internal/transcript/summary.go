package transcript

import (
	"strings"
)

// Only the complete wrapper identifies a previous summary; delimiter collisions
// in user content are accepted, rather than treated as a security boundary.
const (
	SummaryOpen  = "[CONTEXT SUMMARY of older history — lossy; later verbatim messages are newer and take precedence on conflict]"
	SummaryClose = "[/CONTEXT SUMMARY]"
)

// IsSummary reports whether content carries the complete outer wrapper.
func IsSummary(content string) bool {
	return strings.HasPrefix(content, SummaryOpen) && strings.HasSuffix(content, SummaryClose)
}

// CompactionSummaryText returns the text of a stored compaction summary, possibly clipped, without its marks.
func CompactionSummaryText(content string) (string, bool) {
	body, ok := strings.CutPrefix(content, SummaryOpen)
	if !ok {
		return "", false
	}

	return strings.TrimSpace(strings.TrimSuffix(body, SummaryClose)), true
}
