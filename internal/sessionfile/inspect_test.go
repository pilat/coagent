package sessionfile

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
)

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
