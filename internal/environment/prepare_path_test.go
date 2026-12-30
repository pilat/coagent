package environment

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrepareBox_PreservesTheImagesPathAsShellData(t *testing.T) {
	t.Parallel()
	_, write, found := strings.Cut(prepareBoxScript, "image_path=$PATH\n")
	require.True(t, found)
	write, _, found = strings.Cut(write, "chmod 644 \"$profile\"")
	require.True(t, found)
	for _, path := range []string{"/opt/tool/bin:/usr/bin", "/opt/tool dir's/bin:/usr/bin", "/opt/a''b/$data/`name`:/bin"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			profile := filepath.Join(t.TempDir(), "profile")
			script := "profile=$1\nimage_path=$PATH\n" + write + "\nPATH=/later\n. \"$profile\"\nprintf '%s' \"$PATH\"\n"
			cmd := exec.CommandContext(t.Context(), "/bin/sh", "-eu", "-c", script, "prepare-path", profile)
			cmd.Env = []string{"PATH=" + path}
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, "%s", out)
			assert.Equal(t, path+":/later", string(out))
		})
	}
}
