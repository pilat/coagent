package environment

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
)

func TestAdmitFolder(t *testing.T) {
	for _, folder := range []string{"/", "/etc", "/usr", "/usr/local", "/usr/local/bin",
		"/usr/local/libexec", "/usr/local/share", coagenthome.BoxTrustBundlePath,
		"/usr/sbin", "/sbin", "/run", "/proc", "/sys", "/dev", boxRuntimeDir,
		"/proc/one", "/sys/one", "/dev/one", boxRuntimeDir + "/one"} {
		t.Run("reserved "+folder, func(t *testing.T) {
			require.ErrorContains(t, keepBoxOut(folder), "box's own path")
		})
	}
	for _, folder := range []string{"/usr/local/src/x", "/srv/x", "/opt/x"} {
		t.Run("allowed "+folder, func(t *testing.T) {
			require.NoError(t, keepBoxOut(folder))
		})
	}
	base := t.TempDir()
	home := filepath.Join(base, "home", ".coagent")
	project := filepath.Join(base, "project")
	paths := []string{home, project, filepath.Join(home, "private"), filepath.Join(home, "processes"),
		filepath.Join(home, "projects", "one"), filepath.Join(home, "projects", ".temporary", "one"),
		filepath.Join(home, "worktrees", "one")}
	for _, path := range paths {
		require.NoError(t, os.MkdirAll(path, 0o700))
	}
	file := filepath.Join(base, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	link := filepath.Join(base, "link")
	require.NoError(t, os.Symlink(filepath.Dir(home), link))
	last := filepath.Join(base, "last")
	require.NoError(t, os.Symlink(project, last))
	for _, test := range []struct{ name, path, cause string }{
		{name: "missing", path: filepath.Join(base, "absent"), cause: "does not exist"},
		{name: "file", path: file, cause: "not a directory"},
		{name: "last link", path: last, cause: project},
		{name: "middle link", path: filepath.Join(link, ".coagent"), cause: home},
		{name: "home", path: filepath.Dir(home), cause: "would show its box coagent's own folder"},
		{name: "above home", path: base, cause: "would show its box coagent's own folder"},
		{name: "coagent home", path: home, cause: "would show its box coagent's own folder"},
		{name: "private", path: filepath.Join(home, "private"), cause: "would show its box coagent's own folder"},
		{name: "processes", path: filepath.Join(home, "processes"), cause: "would show its box coagent's own folder"},
		{name: "projects root", path: filepath.Join(home, "projects"), cause: "would show its box coagent's own folder"},
		{name: "project", path: filepath.Join(home, "projects", "one")},
		{name: "temporary project", path: filepath.Join(home, "projects", ".temporary", "one")},
		{name: "temporary root", path: filepath.Join(home, "projects", ".temporary")},
		{name: "worktree", path: filepath.Join(home, "worktrees", "one")},
		{name: "outside project", path: project},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := admitFolder(test.path, home)
			if test.cause == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, test.cause)
		})
	}
}

func TestPrepareBox_AbsolutePathsAreReserved(t *testing.T) {
	assert.Contains(t, prepareBoxScript, "\nbundle="+coagenthome.BoxTrustBundlePath+"\n")
	assert.Contains(t, prepareBoxScript, `if [ "${SSL_CERT_FILE-}" = `+coagenthome.BoxTrustBundlePath+` ]; then`)

	paths := regexp.MustCompile(`"/[^"\n]+"|'/[^'\n]+'|/[^ \t\r\n"'$;<>]+`)
	for line := range strings.Lines(prepareBoxScript) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		// The passwd entry names a shell without writing to that executable.
		line = strings.ReplaceAll(line, ":/bin/sh", "")
		for _, path := range paths.FindAllString(line, -1) {
			path = strings.Trim(path, `"'`)
			assert.Error(t, keepBoxOut(path), "preparation path %s is not reserved", path)
		}
	}
}

func TestAdmitFolder_ReservedPathsAreCheckedBeforeLookup(t *testing.T) {
	err := admitFolder(boxRuntimeDir+"/not-present", "/not-present-home")
	require.ErrorContains(t, err, "box's own path")
}

func TestBox_FoldersAboveStayInTheVolume(t *testing.T) {
	userHome := filepath.Join(t.TempDir(), "home")
	home := filepath.Join(userHome, ".coagent")
	require.NoError(t, os.MkdirAll(home, 0o700))
	require.Error(t, keepHomeOut(filepath.Dir(userHome), home))
	for _, folder := range []string{filepath.Join(userHome, "parents", "project"), t.TempDir()} {
		require.NoError(t, keepHomeOut(folder, home))
		b := &box{home: home}
		mounts := []boxMount{
			{target: folder},
			{target: filepath.Join(home, "processes", "project-7")},
			{target: boxRuntimeDir},
		}
		for _, parent := range b.foldersAbove(mounts) {
			assert.True(t, inside(userHome, parent))
			for _, mount := range mounts {
				assert.NotEqual(t, mount.target, parent)
				assert.False(t, inside(mount.target, parent))
			}
		}
	}
}
