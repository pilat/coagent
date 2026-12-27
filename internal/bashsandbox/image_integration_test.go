//go:build linux && integration

package bashsandbox

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/pilat/coagent/internal/procexec"
)

func TestSandboxRunsAnOpenImage(t *testing.T) {
	home := testSandboxHome(t)
	project := testDir(t, filepath.Join(home, "project"))
	runner := testRunnerFromPolicy(t, compileFixturePolicy(t, project, nil), project, "image")
	path := filepath.Join(project, "running-image")
	copySandboxImage(t, path)

	for _, removed := range []bool{false, true} {
		t.Run(map[bool]string{false: "present", true: "removed"}[removed], func(t *testing.T) {
			image, err := os.Open(path)
			require.NoError(t, err)
			defer image.Close()

			if removed {
				require.NoError(t, os.Remove(path))
			}

			env := append(os.Environ(), "COAGENT_TEST_OPEN_IMAGE=1")
			if !removed {
				var host unix.Stat_t
				require.NoError(t, unix.Fstat(int(image.Fd()), &host))
				env = append(env,
					"COAGENT_TEST_IMAGE_DEVICE="+strconv.FormatUint(host.Dev, 10),
					"COAGENT_TEST_IMAGE_INODE="+strconv.FormatUint(host.Ino, 10))
			}

			cmd, err := runner.Command(t.Context(), procexec.Request{
				Image:   image,
				Args:    []string{"-test.run=^TestSandboxOpenImageHelper$", "-test.v"},
				WorkDir: project,
				Env:     env,
			})
			require.NoError(t, err)
			defer procexec.CloseExtraFiles(cmd)
			if !removed {
				assert.False(t, slices.Contains(cmd.Args, "--perms"), "a linked image must not be copied")
			}

			output, err := cmd.CombinedOutput()
			require.NoError(t, err, string(output))
			assert.Contains(t, string(output), "--- PASS: TestSandboxOpenImageHelper")
		})
	}
}

func TestSandboxOpenImageHelper(t *testing.T) {
	if os.Getenv("COAGENT_TEST_OPEN_IMAGE") != "1" {
		return
	}

	assert.Equal(t, imagePath, os.Args[0])
	if value := os.Getenv("COAGENT_TEST_IMAGE_DEVICE"); value != "" {
		device, err := strconv.ParseUint(value, 10, 64)
		require.NoError(t, err)
		inode, err := strconv.ParseUint(os.Getenv("COAGENT_TEST_IMAGE_INODE"), 10, 64)
		require.NoError(t, err)
		var actual unix.Stat_t
		require.NoError(t, unix.Stat(imagePath, &actual))
		assert.Equal(t, device, actual.Dev, "the present image must share the host device")
		assert.Equal(t, inode, actual.Ino, "the present image must share the host inode")
	}
	var filesystem unix.Statfs_t
	require.NoError(t, unix.Statfs(imagePath, &filesystem))
	require.NotZero(t, filesystem.Flags&unix.ST_RDONLY, "the bound image must be read-only")

	file, err := os.OpenFile(imagePath, os.O_WRONLY, 0)
	if file != nil {
		_ = file.Close()
	}

	require.Error(t, err, "the running image must refuse writes")
}

func TestProbe_RefusesAHostWithoutNesting(t *testing.T) {
	home := testSandboxHome(t)
	project := testDir(t, filepath.Join(home, "project"))
	runner := testRunnerFromPolicy(t, compileFixturePolicy(t, project, nil), project, "nesting-probe")
	require.NoError(
		t,
		os.WriteFile(filepath.Join(project, "bwrap"), []byte("#!/bin/sh\necho nesting-refused >&2\nexit 1\n"), 0o700),
	)
	t.Setenv("PATH", project+":/usr/bin:/bin")

	err := probeNestedSandbox(runner, project)
	require.ErrorContains(
		t,
		err,
		"this host does not allow a sandbox inside a sandbox, which an agent's commands need; "+
			"user namespaces may be disabled for setuid bwrap, or Ubuntu 25.04 and newer's AppArmor profile bwrap-userns-restrict may forbid it: "+
			"see Requirements in docs/sandbox-boundary.md",
	)
	assert.ErrorContains(t, err, "nesting-refused")
}

func copySandboxImage(t *testing.T, path string) {
	t.Helper()

	source, err := os.Open("/proc/self/exe")
	require.NoError(t, err)
	defer source.Close()

	require.NoError(t, os.WriteFile(path, nil, 0o700))

	target, err := os.OpenFile(path, os.O_WRONLY, 0)
	require.NoError(t, err)
	written, err := io.Copy(target, source)
	require.NoError(t, err)
	require.NoError(t, target.Close())

	info, err := source.Stat()
	require.NoError(t, err)
	assert.Equal(t, info.Size(), written)
}
