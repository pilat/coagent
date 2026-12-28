package configapply

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/configops"
)

func TestEdit_UnreadableCurrentFileKeepsTheCommitRefusal(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.Mkdir(path, 0o700))
	_, readErr := os.ReadFile(path)
	require.Error(t, readErr)
	service := New(configops.New(path, filepath.Join(dir, "secrets")), nil, nil)
	result, err := service.Edit(t.Context(), 7, validDocumentFixture)
	require.NoError(t, err)
	assert.Regexp(
		t,
		`^Config change rejected — read config for backup: read its content: read /proc/self/fd/[0-9]+: is a directory$`,
		result.Refusal,
	)
	assert.Empty(t, result.Summary)
}

func TestEdit_UnreadableCurrentFileStillValidatesTheCandidate(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.Mkdir(path, 0o700))
	service := New(configops.New(path, filepath.Join(dir, "secrets")), nil, nil)
	result, err := service.Edit(t.Context(), 7, "providers: {}\n")
	require.NoError(t, err)
	assert.Equal(
		t,
		"complete replacement configuration must include at least one model; configuration fragments cannot replace the live document",
		result.Refusal,
	)
	assert.Empty(t, result.Summary)
}
