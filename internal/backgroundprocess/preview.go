package backgroundprocess

import (
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	PreviewText          = "text"
	PreviewEmpty         = "empty"
	PreviewBinaryOmitted = "binary_omitted"
	NothingCaptured      = "nothing was captured: the command printed no text to stdout or stderr"
)

// OutputPreview returns a bounded text preview and its capture status.
func OutputPreview(path string) (string, string) {
	preview, _, readable := ExtractTail(path, TailPreviewLines, TailPreviewBytes)
	if !readable || !utf8.ValidString(preview) {
		return "", PreviewBinaryOmitted
	}

	if preview == "" {
		return "", PreviewEmpty
	}

	return preview, PreviewText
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
