package sessionfile

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/pilat/coagent/internal/humanize"
	"github.com/pilat/coagent/internal/llmwire"
)

// File names a regular file on the daemon's host and its size in bytes.
type File struct {
	Path string
	Size int64
}

// Inspect uses metadata alone so a named pipe cannot block input delivery.
func Inspect(paths []string) ([]File, error) {
	files := make([]File, 0, len(paths))
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			return nil, fmt.Errorf("input file %q is not absolute", path)
		}

		if strings.ContainsFunc(path, unicode.IsControl) {
			return nil, fmt.Errorf("input file %q contains a control character", path)
		}

		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("inspect input file %q: %w", path, err)
		}

		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("input file %q is not a regular file", path)
		}

		files = append(files, File{Path: path, Size: info.Size()})
	}

	return files, nil
}

// Note offers image advice only when read can accept the actual file.
func Note(sender string, files []File) string {
	var note strings.Builder
	if len(files) == 1 {
		fmt.Fprintf(&note, "The %s attached a file:", sender)
	} else {
		fmt.Fprintf(&note, "The %s attached %d files:", sender, len(files))
	}

	image := false

	for i, file := range files {
		if i > 0 {
			note.WriteByte('\n')
		}

		fmt.Fprintf(&note, "\n- name: %s\n- size: %s\n- path: %s",
			filepath.Base(file.Path), humanize.FormatSize(file.Size), file.Path)
		image = readableImage(file) || image
	}

	if image && len(files) == 1 {
		note.WriteString("\n\nUse the read tool on this path to view the image.")
	} else if image {
		note.WriteString("\n\nUse the read tool on an image's path to view it.")
	}

	return note.String()
}

func readableImage(file File) bool {
	if file.Size > llmwire.MaxImageBytes {
		return false
	}

	f, err := os.Open(file.Path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()

	var head [12]byte
	n, _ := io.ReadFull(f, head[:])

	return llmwire.ImageMIME(head[:n]) != ""
}
