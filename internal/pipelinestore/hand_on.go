package pipelinestore

import (
	"strings"
	"unicode/utf8"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/pipeline"
)

// HandedOnBytes lets a script receive the texts of every block a pipeline can have: Linux limits what one
// program gets.
const HandedOnBytes = 24 * 1024

// OutputMargin retains preceding text to recognize any registered value split by a captured tail.
func OutputMargin() int {
	return max(32*1024, logger.RelayBufferSize()-logger.MaxRelayLineBytes)
}

func handOnOutput(end pipeline.Output) pipeline.Output {
	text, textCut := handOn(end.Text, end.TextCut)
	reason, reasonCut := handOn(end.Reason, false)
	errors, errorsCut := handOn(end.Errors, end.ErrorsCut)
	end.Text = text
	end.TextCut = end.TextCut || textCut
	end.Reason = reason
	end.Errors = errors
	end.ErrorsCut = end.ErrorsCut || errorsCut || (errors == "" && reasonCut)

	return end
}

// handOn masks complete text before cutting it; a captured tail needs its margin to omit a split secret.
// It trims trailing line breaks and reports whether the beginning is missing.
func handOn(text string, capturedCut bool) (string, bool) {
	if capturedCut {
		text, _ = logger.RedactTail(text, HandedOnBytes)
	} else {
		text = logger.Redact(text)
	}

	text = strings.ToValidUTF8(text, "\uFFFD")
	start := max(0, len(text)-HandedOnBytes)

	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}

	return strings.TrimRight(text[start:], "\r\n"), capturedCut || start > 0
}
