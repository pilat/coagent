package transcript

import (
	"github.com/pilat/coagent/internal/llmwire"
)

// imageTokenCeiling bounds the estimator's per-image charge when dimensions
// are absent.
const imageTokenCeiling = 8192

const imagePatchQuantumPx = 28

// EstimateText is the len/4 rule applied to raw text.
func EstimateText(text string) int {
	return len(text) / 4
}

// EstimateTokens is a rough estimate of the conversation's own size — never
// persisted, never truth. Tool-call Arguments count: file bodies live there.
func EstimateTokens(messages []llmwire.Message) int {
	total := 0
	for _, msg := range messages {
		total += len(msg.Content) / 4
		total += len(msg.ReasoningContent) / 4

		for _, tc := range msg.ToolCalls {
			total += len(tc.Arguments) / 4
		}

		for _, ref := range msg.Images {
			total += imageTokenEstimate(ref)
		}
	}

	return total
}

// The measured patch quantum avoids making dimensioned image cost depend
// on file size, which does not predict provider token cost.
func imageTokenEstimate(ref llmwire.ImageRef) int {
	if ref.Width > 0 && ref.Height > 0 {
		q := imagePatchQuantumPx

		return ((ref.Width + q - 1) / q) * ((ref.Height + q - 1) / q)
	}

	// Without dimensions, size capped: providers downscale oversized images,
	// so raw Size/4 would over-count ordinary photos.
	return min(int(ref.Size)/4, imageTokenCeiling)
}
