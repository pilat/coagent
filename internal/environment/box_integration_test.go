//go:build integration && linux

package environment

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
)

func engineUser() string {
	return strconv.Itoa(os.Getuid()) + ":" + strconv.Itoa(os.Getgid())
}

func TestBoxEngine_ShowsOnlyTheProject(t *testing.T) {
	f := newEngineFixture(t)
	t.Setenv("COAGENT_SERVER_CANARY", "server-only")
	config := filepath.Join(f.base, "docker-config")
	require.NoError(t, os.Mkdir(config, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(config, "config.json"), []byte(
		`{"proxies":{"default":{"httpProxy":"http://test:password@proxy.invalid:9","httpsProxy":"http://proxy.invalid:9","ftpProxy":"http://proxy.invalid:9","allProxy":"http://proxy.invalid:9","noProxy":"test.invalid"}}}`,
	), 0o600))
	t.Setenv("DOCKER_CONFIG", config)
	for _, path := range []string{filepath.Join(f.home, ".coagent", "private"), filepath.Join(f.base, "projects", "neighbour"), filepath.Join(f.base, "private")} {
		require.NoError(t, os.WriteFile(path, []byte("host-only"), 0o600))
	}
	a := f.start(t, "sleep 300")
	assert.Empty(
		t,
		f.shell(t, "printf '%s' \"${COAGENT_SERVER_CANARY-}\"; env | grep -i proxy | cut -d= -f2- | tr -d '\\n'"),
	)
	assert.Equal(t, "lo", f.shell(t, "ls /sys/class/net"))
	for _, path := range []string{filepath.Join(f.home, ".coagent", "private"), filepath.Join(f.base, "projects", "neighbour"), filepath.Join(f.base, "private")} {
		assert.Equal(t, "hidden", f.shell(t, "test ! -e "+engineQuote(path)+" && echo hidden"))
	}
	assert.Equal(
		t,
		"read-only",
		f.shell(t, "if touch /run/coagent/forbidden 2>/dev/null; then exit 1; else echo read-only; fi"),
	)
	file := filepath.Join(f.folder, "made")
	f.shell(t, "touch "+engineQuote(file))
	info, err := os.Stat(file)
	require.NoError(t, err)
	assert.Equal(t, uint32(os.Getuid()), info.Sys().(*syscall.Stat_t).Uid)
	groups, err := os.Getgroups()
	require.NoError(t, err)
	groups = append(groups, os.Getgid())
	slices.Sort(groups)
	var expectedGroups []string
	for _, group := range slices.Compact(groups) {
		expectedGroups = append(expectedGroups, strconv.Itoa(group))
	}
	assert.ElementsMatch(t, expectedGroups, strings.Fields(f.shell(t, "id -G")))
	assert.Equal(t, "0", f.shell(t, "sudo id -u"))
	assert.Equal(t, "00000000000000fb", f.shell(t, "sudo sh -c 'grep ^CapEff: /proc/self/status' | cut -f2"))
	assert.Equal(
		t,
		"true 4294967296 4294967296 2048 none",
		f.docker(
			t,
			"inspect",
			"--format",
			"{{.HostConfig.Init}} {{.HostConfig.Memory}} {{.HostConfig.MemorySwap}} {{.HostConfig.PidsLimit}} {{.HostConfig.NetworkMode}}",
			f.box.name,
		),
	)
	mounts, err := f.box.findMounts()
	require.NoError(t, err)
	assert.Len(t, mounts, 3)
	assert.Equal(t, f.folder, mounts[0].source)
	assert.Equal(t, "/run/coagent", mounts[2].target)
	assert.True(t, mounts[2].readOnly)
	assert.Equal(t, "4", f.docker(t, "inspect", "--format", "{{len .Mounts}}", f.box.name))
	t.Run("id without a passwd line", func(t *testing.T) {
		if f.shell(t, "getent passwd "+strconv.Itoa(os.Getuid())+" | cut -d: -f1") != "coagent" {
			t.Skip("operator id already has a passwd line in the image")
		}
		assert.Equal(t, "coagent", f.shell(t, "whoami"))
	})
	a.Kill()
	engineDone(t, a)
}

func TestBoxEngine_KeepsTheServersTimeZone(t *testing.T) {
	f := newEngineFixture(t)
	a := f.start(t, "sleep 300")
	_, offset := time.Now().Zone()
	assert.Equal(
		t,
		fmt.Sprintf("%s %d", time.Local, offset),
		f.docker(t, "exec", "--user", engineUser(), f.box.name, "/run/coagent/coagent", "__coagent_box_zone"),
	)
	assert.Equal(t, "/run/coagent/localtime", f.shell(t, "readlink /etc/localtime"))
	a.Kill()
	engineDone(t, a)
}

func TestBoxEngine_AReplacedFolderIsMountedAtTheNextStart(t *testing.T) {
	f := newEngineFixture(t)
	require.NoError(t, os.WriteFile(filepath.Join(f.folder, "old"), nil, 0o600))
	a := f.start(t, "sleep 300")
	require.NoError(t, os.Rename(f.folder, f.folder+".old"))
	require.NoError(t, os.Mkdir(f.folder, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(f.folder, "new"), nil, 0o600))
	assert.True(t, a.Stale())
	assert.Equal(t, "old", f.shell(t, "ls -A "+engineQuote(f.folder)))
	a.Kill()
	engineDone(t, a)
	b := f.start(t, "sleep 300")
	assert.Equal(t, "new", f.shell(t, "ls -A "+engineQuote(f.folder)))
	b.Kill()
	engineDone(t, b)
	require.NoError(t, os.Rename(f.folder, f.folder+".new"))
	c := f.service.StartAgent(fTree(f), "sh:true")
	engineDone(t, c)
	require.ErrorContains(t, c.Err(), f.folder)
	assert.ErrorContains(t, c.Err(), "does not exist")
}

func TestBoxEngine_ASwappedFolderIsNotAdmitted(t *testing.T) {
	f := newEngineFixture(t)
	a := f.start(t, "sleep 300")
	a.Kill()
	engineDone(t, a)
	mounts, err := f.box.findMounts()
	require.NoError(t, err)
	require.NoError(t, os.Rename(f.folder, f.folder+".old"))
	other := filepath.Join(f.base, "other")
	require.NoError(t, os.Mkdir(other, 0o700))
	require.NoError(t, os.Symlink(other, f.folder))
	f.docker(t, "start", f.box.name)
	err = f.box.open(t.Context(), mounts)
	require.ErrorContains(t, err, "changed while its box was starting")
	require.ErrorContains(t, f.box.abandon(t.Context(), err), "changed while its box was starting")
	assert.Equal(t, "false", f.docker(t, "inspect", "--format", "{{.State.Running}}", f.box.name))
}

func TestBoxEngine_ToolsSurviveAStop(t *testing.T) {
	f := newEngineFixture(t, engineListedFiles(t))
	a := f.start(t, "sleep 300")
	bundle := f.shell(t, "sha256sum "+engineQuote(coagenthome.BoxTrustBundlePath))
	f.shell(t, "sudo touch /opt/coagent-tool; touch \"$HOME/installed\"")
	a.Kill()
	engineDone(t, a)
	b := f.start(t, "sleep 300")
	assert.Equal(t, bundle, f.shell(t, "sha256sum "+engineQuote(coagenthome.BoxTrustBundlePath)))
	assert.Equal(t, "kept", f.shell(t, "test -f /opt/coagent-tool && test -f \"$HOME/installed\" && echo kept"))
	b.Kill()
	engineDone(t, b)
}

func TestBoxEngine_ARemovedFolderRemovesItsBox(t *testing.T) {
	f := newEngineFixture(t)
	require.NoError(t, os.WriteFile(filepath.Join(f.folder, "operator-file"), []byte("keep"), 0o600))
	a := f.start(t, "sleep 300")
	f.shell(t, "touch \"$HOME/installed\"")
	require.NoError(t, os.Rename(f.folder, f.folder+".removed"))
	require.NoError(t, f.service.PrepareBoxes(t.Context()))
	engineDone(t, a)
	filter := "label=" + boxHomeLabel + "=" + f.box.home
	assert.Empty(t, f.docker(t, "ps", "--all", "--quiet", "--filter", filter))
	assert.Empty(t, f.docker(t, "volume", "ls", "--quiet", "--filter", filter))
	assert.DirExists(t, f.folder+".removed")
	content, err := os.ReadFile(filepath.Join(f.folder+".removed", "operator-file"))
	require.NoError(t, err)
	assert.Equal(t, "keep", string(content))
}

func TestBoxEngine_ReplacesAVolumeFromAnotherFolder(t *testing.T) {
	f := newEngineFixture(t)
	old := filepath.Join(f.base, "old ' folder\nwith newline")
	require.NoError(t, os.Mkdir(old, 0o700))
	f.docker(t, "volume", "create", "--label", boxHomeLabel+"="+f.box.home,
		"--label", boxFolderLabel+"="+old, f.box.name)
	a := f.start(t, "sleep 300")
	assert.Equal(
		t,
		f.folder,
		f.docker(t, "volume", "inspect", "--format", `{{index .Labels "coagent.folder"}}`, f.box.name),
	)
	require.NoError(t, os.Rename(old, old+".gone"))
	require.NoError(t, f.service.PrepareBoxes(t.Context()))
	engineDone(t, a)
	filter := "label=" + boxHomeLabel + "=" + f.box.home
	assert.Equal(t, f.box.name, f.docker(t, "ps", "--all", "--filter", filter, "--format", "{{.Names}}"))
	assert.Equal(t, f.box.name, f.docker(t, "volume", "ls", "--quiet", "--filter", filter))
	b := f.start(t, "sleep 300")
	f.shell(t, "touch \"$HOME/kept\"")
	b.Kill()
	engineDone(t, b)
	f.docker(t, "rm", f.box.name)
	c := f.start(t, "sleep 300")
	assert.Equal(t, "kept", f.shell(t, "test -f \"$HOME/kept\" && echo kept"))
	c.Kill()
	engineDone(t, c)
}
