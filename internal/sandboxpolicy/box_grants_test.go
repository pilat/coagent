package sandboxpolicy

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompile_BoxGrantsComeLast(t *testing.T) {
	f := newFixture(t)
	private := filepath.Join(f.home, "private")
	output := filepath.Join(private, "processes")
	require.NoError(t, os.MkdirAll(output, 0o700))
	socket := f.writeFile(t, filepath.Join(private, "agent.sock"), "socket fixture")

	request := Request{
		ProjectRoot:       f.project,
		WorkDir:           f.project,
		ProcessOutputRoot: output,
		GlobalRules:       []Rule{{Deny: private}},
		Masked:            []string{private, socket},
	}
	withoutGrants, err := Compile(request)
	require.NoError(t, err)
	assert.False(t, withoutGrants.AllowsRead(output))
	assert.False(t, withoutGrants.AllowsRead(socket))

	request.BoxGrants = []Rule{
		{Allow: output, Mode: ModeReadWrite},
		{Allow: socket},
	}
	policy, err := Compile(request)
	require.NoError(t, err)
	assert.True(t, policy.AllowsWrite(filepath.Join(output, "capture")))
	assert.True(t, policy.AllowsRead(socket))
	assert.False(t, policy.AllowsWrite(socket))
	assert.False(t, policy.AllowsRead(filepath.Join(private, "secrets")))
	assert.Equal(t, []string{output, socket}, []string{
		policy.Entries[len(policy.Entries)-2].Path,
		policy.Entries[len(policy.Entries)-1].Path,
	})
	assert.NotEqual(t, withoutGrants.Digest, policy.Digest)

	request.BoxGrants[0].Mode = ModeReadOnly
	readOnly, err := Compile(request)
	require.NoError(t, err)
	assert.NotEqual(t, policy.Digest, readOnly.Digest)
}
