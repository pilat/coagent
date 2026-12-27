package sessionfile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
)

func TestNote(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	pdf := filepath.Join(dir, "report.pdf")

	require.NoError(t, os.WriteFile(pdf, []byte("%PDF-1.4 body"), 0o600))

	files := []Inspected{Inspect(0, pdf, func(string) bool { return true })}

	require.Empty(t, files[0].Refusal)

	want := "The user attached a file:\n- name: report.pdf\n- size: 13B\n- path: " + pdf

	assert.Equal(t, want, Note("user", files))
	assert.Equal(t, "The program attached a file:"+want[len("The user attached a file:"):], Note("program", files))

	for _, size := range []int{llmwire.MaxImageBytes, llmwire.MaxImageBytes + 1} {
		path := filepath.Join(dir, "image.png")
		content := make([]byte, size)

		copy(content, []byte{0x89, 'P', 'N', 'G'})
		require.NoError(t, os.WriteFile(path, content, 0o600))

		image := []Inspected{Inspect(0, path, func(string) bool { return true })}

		require.Empty(t, image[0].Refusal)

		note := Note("user", image)

		if size == llmwire.MaxImageBytes {
			assert.Contains(t, note, "\n\nUse the read tool on this path to view the image.")

			both := Note("user", append(files, image...))

			assert.Contains(t, both, "The user attached 2 files:\n- name: report.pdf")
			assert.Contains(t, both, "- path: "+pdf+"\n\n- name: image.png")
			assert.Contains(t, both, "\n\nUse the read tool on an image's path to view it.")
		} else {
			assert.NotContains(t, note, "Use the read tool")
		}
	}
}
