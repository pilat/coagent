package safefile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sandboxpolicy"
)

func TestReadable(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	denied := filepath.Join(dir, "denied")
	require.NoError(t, os.Mkdir(denied, 0o700))
	file := filepath.Join(denied, "private")
	require.NoError(t, os.WriteFile(file, []byte("private"), 0o600))
	link := filepath.Join(dir, "link")
	require.NoError(t, os.Symlink(file, link))
	policy := sandboxpolicy.Policy{Entries: []sandboxpolicy.Entry{
		{
			Path:   "/",
			Action: sandboxpolicy.ActionAllow,
			Mode:   sandboxpolicy.ModeReadOnly,
		},
		{
			Path:   denied,
			Action: sandboxpolicy.ActionDeny,
		},
	}}
	assert.False(t, Readable(policy, denied))
	assert.False(t, Readable(policy, file))
	assert.False(t, Readable(policy, link))
	assert.False(t, Readable(policy, filepath.Join(denied, "missing", "tail")))
	assert.True(t, Readable(policy, filepath.Join(dir, "allowed")))
	policy.Entries = append(policy.Entries, sandboxpolicy.Entry{
		Path:   file,
		Action: sandboxpolicy.ActionAllow,
		Mode:   sandboxpolicy.ModeReadOnly,
	})
	assert.True(t, Readable(policy, file))
	assert.True(t, Readable(policy, link))
	assert.True(t, Readable(sandboxpolicy.Policy{}, file))
}
