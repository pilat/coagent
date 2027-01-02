//go:build integration && linux

package environment

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
)

func TestBoxEngine_PreparationRefusesLinks(t *testing.T) {
	for _, test := range []struct{ path, file string }{
		{path: "/usr/local/libexec", file: "coagent-root"},
		{path: "/usr/local/bin", file: "sudo"},
		{path: "/etc/passwd"},
		{path: "/etc/profile.d", file: "00-coagent-path.sh"},
		{path: "/etc/profile.d/00-coagent-path.sh"},
		{path: "/etc/ssh/ssh_config.d/00-coagent.conf"},
		{path: "/etc/ssh/ssh_config.d", file: "00-coagent.conf"},
		{path: coagenthome.BoxTrustBundlePath},
		{path: filepath.Dir(coagenthome.BoxTrustBundlePath), file: filepath.Base(coagenthome.BoxTrustBundlePath)},
	} {
		files := engineListedFiles(t)
		files[coagenthome.BoxSSHConfigFileName] = []byte("Host nas\n")
		t.Run(filepath.Base(test.path), func(t *testing.T) {
			f := newEngineFixture(t, files)
			a := f.start(t, "sleep 300")
			target := engineLinkTarget(t, f, test.path, test.file)
			f.shell(t, "sudo sh -c "+engineQuote("mv "+engineQuote(test.path)+" "+
				engineQuote(test.path+".saved")+"; ln -s "+engineQuote(target)+" "+engineQuote(test.path)))
			a.Kill()
			engineDone(t, a)
			checked := test.path
			if test.file != "" {
				checked = filepath.Join(test.path, test.file)
			}
			engineRefusedStart(t, f, checked+" leads through a link in the box; "+
				"remove the container, then its volume if needed")
			if test.file != "" {
				assert.NoFileExists(t, filepath.Join(target, test.file))
			}
		})
	}
}

func TestBoxEngine_PreparationLeavesLinkedSSHConfigWithoutSSHNames(t *testing.T) {
	f := newEngineFixture(t)
	a := f.start(t, "sleep 300")
	dir := "/etc/ssh/ssh_config.d"
	target := engineLinkTarget(t, f, dir, "00-coagent.conf")
	config := filepath.Join(target, "00-coagent.conf")
	const contents = "Host image-alias\n"
	require.NoError(t, os.WriteFile(config, []byte(contents), 0o600))
	f.shell(t, "sudo sh -c "+engineQuote("mv "+engineQuote(dir)+" "+engineQuote(dir+".saved")+
		"; ln -s "+engineQuote(target)+" "+engineQuote(dir)))
	a.Kill()
	engineDone(t, a)

	f.start(t, "sleep 300")
	data, err := os.ReadFile(config)
	require.NoError(t, err)
	assert.Equal(t, contents, string(data))
}

func TestBoxEngine_ALinkAboveTheProjectIsRefused(t *testing.T) {
	f := engineProjectBelowHome(t)
	a := f.start(t, "sleep 300")
	parent := filepath.Dir(f.folder)
	saved := parent + ".saved"
	f.shell(t, "mv "+engineQuote(parent)+" "+engineQuote(saved)+"; ln -s "+
		engineQuote(saved)+" "+engineQuote(parent))
	a.Kill()
	engineDone(t, a)
	engineRefusedStart(t, f, "changed while its box was starting")
	files, err := os.ReadDir(f.folder)
	require.NoError(t, err)
	assert.Empty(t, files)
}

func TestBoxEngine_ALinkInTheBoxesHomeIsRefused(t *testing.T) {
	f := engineProjectBelowHome(t)
	a := f.start(t, "sleep 300")
	processes := filepath.Join(f.folder, "processes")
	t.Cleanup(func() {
		if _, err := os.Stat(processes); os.IsNotExist(err) {
			return
		}
		f.docker(t, "start", f.box.name)
		f.docker(t, "exec", "--user=0:0", f.box.name, "chown", "-R", engineUser(), "--", processes)
		f.docker(t, "stop", "--time=0", f.box.name)
	})
	f.shell(t, "mv \"$HOME/.coagent\" \"$HOME/.coagent.saved\"; ln -s "+
		engineQuote(f.folder)+" \"$HOME/.coagent\"")
	a.Kill()
	engineDone(t, a)
	engineRefusedStart(t, f, "changed while its box was starting")
	for _, level := range []struct{ folder, child string }{
		{folder: f.folder, child: "processes"},
		{folder: processes, child: "project-7"},
	} {
		entries, err := os.ReadDir(level.folder)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		assert.Equal(t, level.child, entries[0].Name())
		assert.True(t, entries[0].IsDir())
		info, err := entries[0].Info()
		require.NoError(t, err)
		assert.Zero(t, info.Sys().(*syscall.Stat_t).Uid)
	}
	entries, err := os.ReadDir(filepath.Join(processes, "project-7"))
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func engineLinkTarget(t *testing.T, f *engineFixture, path, file string) string {
	t.Helper()
	target := filepath.Join(f.folder, "redirected")
	if file == "" {
		content := f.shell(t, "cat "+engineQuote(path))
		require.NoError(t, os.WriteFile(target, []byte(content+"\n"), 0o600))
		return target
	}
	require.NoError(t, os.Mkdir(target, 0o700))
	t.Cleanup(func() {
		if err := os.Remove(filepath.Join(target, file)); !os.IsNotExist(err) {
			assert.NoError(t, err)
		}
	})
	return target
}

func engineProjectBelowHome(t *testing.T) *engineFixture {
	t.Helper()
	f := newEngineFixture(t)
	f.folder = filepath.Join(f.home, "projects", "one")
	f.box.folder = f.folder
	require.NoError(t, os.MkdirAll(f.folder, 0o700))
	return f
}

func engineRefusedStart(t *testing.T, f *engineFixture, cause string) {
	t.Helper()
	marker := filepath.Join(f.folder, "agent-entered")
	a := f.service.StartAgent(fTree(f), "sh:touch "+engineQuote(marker))
	t.Cleanup(func() {
		a.Kill()
		engineDone(t, a)
	})
	engineDone(t, a)
	require.ErrorContains(t, a.Err(), cause)
	select {
	case <-a.Started():
		t.Error("an agent entered the refused box")
	default:
	}
	assert.NoFileExists(t, marker)
	assert.Equal(t, "false", f.docker(t, "inspect", "--format", "{{.State.Running}}", f.box.name))
}
