package pipelinestore

import (
	"strings"
	"unicode/utf8"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/pipeline"
)

const (
	// HandedOnBytes bounds what one block hands on to later ones.
	HandedOnBytes = 24 * 1024
)

func handOnOutput(end pipeline.Output) pipeline.Output {
	text, textCut := handOn(end.Text)
	reason, errorsCut := handOn(end.Reason)
	end.Text = text
	end.TextCut = end.TextCut || textCut
	end.Reason = reason
	end.ErrorsCut = end.ErrorsCut || errorsCut

	return end
}

// handOn masks a text and keeps the end that later blocks get, without the last line breaks. It reports whether
// the beginning was left out.
func handOn(text string) (string, bool) {
	text = strings.ToValidUTF8(logger.Redact(text), "\uFFFD")
	start := max(0, len(text)-HandedOnBytes)

	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}

	return strings.TrimRight(text[start:], "\r\n"), start > 0
}
