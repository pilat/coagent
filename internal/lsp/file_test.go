package lsp

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveFileConfinesLexically(t *testing.T) {
	workDir := t.TempDir()
	relative, err := resolveFile(workDir, "nested/file.go")
	require.NoError(t, err)
	abs, err := resolveFile(workDir, filepath.Join(workDir, "nested/file.go"))
	require.NoError(t, err)
	assert.Equal(t, relative, abs)
	_, err = resolveFile(workDir, "../outside.go")
	require.Error(t, err)
	_, err = resolveFile(workDir, workDir+"2/file.go")
	require.Error(t, err)
}
