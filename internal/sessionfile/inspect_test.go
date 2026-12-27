package sessionfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
)

func TestInspect_AHiddenFileReadsAsMissing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	hidden := filepath.Join(dir, "hidden")
	missing := filepath.Join(dir, "missing")
	require.NoError(t, os.WriteFile(hidden, []byte("private"), 0o600))
	inspected := Inspect(0, hidden, func(string) bool { return false })
	absent := Inspect(0, missing, func(string) bool { return true })
	require.NotEmpty(t, inspected.Refusal)
	assert.Equal(t, strings.ReplaceAll(absent.Refusal, missing, hidden), inspected.Refusal)
	assert.Zero(t, inspected.Size)
	assert.False(t, inspected.Image)
	assert.False(t, inspected.Uploaded)
}

func TestNamesInput(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	project, err := coagenthome.ProcessProjectDir(7)
	require.NoError(t, err)
	dir := filepath.Join(project, coagenthome.InputFilesDirName)
	assert.True(t, NamesInput(7, filepath.Join(dir, "42", "not-written", "report.txt")))
	for _, path := range []string{
		"relative",
		dir,
		dir + "-other/file",
		dir + "/42/../report.txt",
		filepath.Join(filepath.Dir(project), "project-8", coagenthome.InputFilesDirName, "report.txt"),
	} {
		assert.False(t, NamesInput(7, path), path)
	}
}
