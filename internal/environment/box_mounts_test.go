package environment

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMountPoints_EscapedNames(t *testing.T) {
	for _, suffix := range []string{"", "\u00a0", "\u3000", "\r", "\v", "\f"} {
		t.Run(fmt.Sprintf("suffix %q", suffix), func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(
				t,
				os.WriteFile(
					filepath.Join(dir, "mountinfo"),
					[]byte(
						"1 0 8:2 /a\\040b\\134c\\011d\\012e"+suffix+" /target\\040name"+suffix+" rw - ext4 /dev/test rw\n",
					),
					0o600,
				),
			)
			points, err := readMountPoints(".." + dir)
			require.NoError(t, err)
			assert.Equal(
				t,
				[]mountPoint{{device: "8:2", root: "/a b\\c\td\ne" + suffix, target: "/target name" + suffix}},
				points,
			)
		})
	}
}

func TestDockerMount_PreservesTrailingWhitespace(t *testing.T) {
	for _, suffix := range []string{" ", "\u00a0", "\u3000", "\r"} {
		t.Run(fmt.Sprintf("suffix %q", suffix), func(t *testing.T) {
			want := []string{"type=bind", "src=/source", "dst=/target" + suffix}
			argument := strings.TrimPrefix(dockerMount(want...), "--mount=")
			actual, err := csv.NewReader(strings.NewReader(argument)).Read()
			require.NoError(t, err)
			assert.Equal(t, want, actual)
		})
	}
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
