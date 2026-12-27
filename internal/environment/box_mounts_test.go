package environment

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMountPoints_EscapedNames(t *testing.T) {
	dir := t.TempDir()
	require.NoError(
		t,
		os.WriteFile(
			filepath.Join(dir, "mountinfo"),
			[]byte("1 0 8:2 /a\\040b\\134c\\011d\\012e /target\\040name rw - ext4 /dev/test rw\n"),
			0o600,
		),
	)
	points, err := readMountPoints(".." + dir)
	require.NoError(t, err)
	assert.Equal(t, []mountPoint{{device: "8:2", root: "/a b\\c\td\ne", target: "/target name"}}, points)
}

func TestSourceOf_LastMountOnAPathWins(t *testing.T) {
	t.Parallel()
	points := []mountPoint{
		{device: "8:2", root: "/", target: "/"},
		{device: "8:2", root: "/old", target: "/project"},
		{device: "8:2", root: "/new", target: "/project"},
	}
	assert.Equal(t, mountPoint{device: "8:2", root: "/new/file"}, sourceOf(points, "/project/file"))
	assert.Equal(t, mountPoint{device: "8:2", root: "/new"}, sourceOf(points, "/project"))
	assert.Equal(t, mountPoint{device: "8:2", root: "/project-other"}, sourceOf(points, "/project-other"))
}
