package sessionfile

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/pilat/coagent/internal/humanize"
)

// Note renders the agent's inspection without touching a named file on the server.
func Note(sender string, files []Inspected) string {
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
		image = file.Image || image
	}

	if image && len(files) == 1 {
		note.WriteString("\n\nUse the read tool on this path to view the image.")
	} else if image {
		note.WriteString("\n\nUse the read tool on an image's path to view it.")
	}

	return note.String()
}
