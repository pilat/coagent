//go:build integration && linux

package environment

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoxEngine_EndsOneTree(t *testing.T) {
	f := newEngineFixture(t)
	ready := filepath.Join(f.folder, "ready")
	a := f.start(
		t,
		"sleep 300 & (setsid sleep 301 &); sudo sleep 302 & (sleep 303 & kill -STOP $!); touch "+engineQuote(
			ready,
		)+"; wait",
	)
	b := f.start(t, "sleep 400")
	require.Eventually(t, func() bool {
		_, err := os.Stat(ready)
		return err == nil
	}, 10*time.Second, 20*time.Millisecond)
	before := f.docker(t, "top", f.box.name, "-eo", "pid,user,stat,args")
	assert.Contains(t, before, "sleep 300")
	assert.Contains(t, before, "sleep 301")
	assert.Contains(t, before, "sleep 302")
	assert.Contains(t, before, "sleep 303")
	a.Kill()
	engineDone(t, a)
	after := f.docker(t, "top", f.box.name, "-eo", "pid,user,stat,args")
	for _, command := range []string{"sleep 300", "sleep 301", "sleep 302", "sleep 303"} {
		assert.NotContains(t, after, command)
	}
	assert.Contains(t, after, "sleep 400")
	select {
	case <-b.Done():
		t.Fatalf("neighbour ended: %v", b.Err())
	default:
	}
	f.docker(t, "exec", "--user=0:0", f.box.name, "mv", "/usr/bin/setpriv", "/usr/bin/setpriv.off")
	err := f.box.endTree(t.Context(), b.(*boxAgent).mark)
	require.ErrorContains(t, err, "could not look for the processes of the tree")
	f.docker(t, "exec", "--user=0:0", f.box.name, "mv", "/usr/bin/setpriv.off", "/usr/bin/setpriv")
	b.Kill()
	engineDone(t, b)
	assert.Equal(t, "false", f.docker(t, "inspect", "--format", "{{.State.Running}}", f.box.name))
}

func TestBoxEngine_AnotherServerStopsAFrozenAgent(t *testing.T) {
	f := newEngineFixture(t)
	a := f.start(t, "sleep 300")
	f.shell(t, "pkill -STOP -f '^/run/coagent/coagent __coagent_agent'")
	require.NoError(t, New(nil, engineBoxFiles(t)).PrepareBoxes(t.Context()))
	engineDone(t, a)
	assert.Equal(t, "false", f.docker(t, "inspect", "--format", "{{.State.Running}}", f.box.name))
}

func TestBoxEngine_GitKeepsRecordsOfWorktreesElsewhere(t *testing.T) {
	f := newEngineFixture(t)
	git := func(args ...string) {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", f.folder}, args...)...).CombinedOutput()
		require.NoError(t, err, "%s", out)
	}
	git("init", "--quiet", "-b", "main")
	git(
		"-c",
		"user.name=Test",
		"-c",
		"user.email=test@example.invalid",
		"commit",
		"--quiet",
		"--allow-empty",
		"-m",
		"initial",
	)
	side := filepath.Join(f.base, "side")
	git("worktree", "add", "--quiet", "-b", "side", side)
	record := filepath.Join(f.folder, ".git", "worktrees", "side")
	records, err := os.OpenRoot(record)
	require.NoError(t, err)
	defer records.Close()
	old := time.Now().Add(-400 * 24 * time.Hour)
	require.NoError(t, fs.WalkDir(records.FS(), ".", func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return records.Chtimes(path, old, old)
	}))
	a := f.start(t, "sleep 300")
	assert.Equal(t, "never", f.shell(t, "cd "+engineQuote(f.folder)+"; git config gc.worktreePruneExpire"))
	f.shell(t, "cd "+engineQuote(f.folder)+"; git gc --quiet; git -c gc.auto=1 gc --auto")
	assert.DirExists(t, record)
	assert.Equal(t, "hidden", f.shell(t, "test ! -e "+engineQuote(side)+" && echo hidden"))
	a.Kill()
	engineDone(t, a)
}
