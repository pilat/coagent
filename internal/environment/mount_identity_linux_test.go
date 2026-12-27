//go:build linux

package environment

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMountIdentity_BirthTimeDistinguishesTheSameInode(t *testing.T) {
	t.Parallel()

	path := t.TempDir()
	current := inspectMount(path)
	require.True(t, current.present)
	previous := current
	previous.birth.Nsec++
	mount := mountIdentity{path: path, object: previous}

	assert.Equal(t, current.major, previous.major)
	assert.Equal(t, current.minor, previous.minor)
	assert.Equal(t, current.inode, previous.inode)
	assert.NotEqual(t, current.birth, previous.birth)
	assert.True(t, mount.stale(), "birth time must distinguish a reused device and inode")
}
