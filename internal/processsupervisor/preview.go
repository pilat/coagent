package processsupervisor

import (
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pilat/coagent/internal/sessionwire"
)

// OutputPreview returns a bounded text preview and its capture status.
func OutputPreview(path string) sessionwire.OutputPreview {
	preview, _, readable := ExtractTail(path, TailPreviewLines, sessionwire.OutputPreviewBytes)
	if !readable || !utf8.ValidString(preview) {
		return sessionwire.OutputPreview{Status: sessionwire.PreviewBinaryOmitted}
	}

	if preview == "" {
		return sessionwire.OutputPreview{Status: sessionwire.PreviewEmpty}
	}

	return sessionwire.OutputPreview{Status: sessionwire.PreviewText, Text: preview}
}

func boundedTailPreview(file *os.File, size int64, maxLines int, maxBytes int64) (string, bool, bool) {
	output, _, err := readTail(file, size, maxBytes)
	if err != nil {
		return "", false, false
	}

	for len(output) > 0 && !utf8.RuneStart(output[0]) {
		output = output[1:]
	}

	text := strings.TrimRightFunc(string(output), unicode.IsSpace)

	lines := strings.Split(text, "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}

	return strings.Join(lines, "\n"), true, true
}
