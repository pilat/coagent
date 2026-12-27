package agentserver

import (
	"unicode/utf8"

	"github.com/pilat/coagent/internal/sessionwire"
)

func boundedProcessPreview(status, text string) sessionwire.OutputPreview {
	switch status {
	case sessionwire.PreviewText:
		text = text[:min(len(text), sessionwire.OutputPreviewBytes)]
		for !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}

		return sessionwire.OutputPreview{Status: status, Text: text}
	case sessionwire.PreviewEmpty:
		return sessionwire.OutputPreview{Status: status}
	default:
		return sessionwire.OutputPreview{Status: sessionwire.PreviewBinaryOmitted}
	}
}
