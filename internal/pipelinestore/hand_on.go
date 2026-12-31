package pipelinestore

import (
	"strings"
	"unicode/utf8"

	"github.com/pilat/coagent/internal/logger"
)

const (
	// HandedOnBytes bounds what one block hands on to later ones.
	HandedOnBytes = 24 * 1024
)

// HandOn masks a text and keeps the end that later blocks get, without the last line breaks. It reports whether
// the beginning was left out.
func HandOn(text string) (string, bool) {
	text = strings.ToValidUTF8(logger.Redact(text), "\uFFFD")
	start := max(0, len(text)-HandedOnBytes)

	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}

	return strings.TrimRight(text[start:], "\r\n"), start > 0
}
