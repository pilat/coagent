//go:build integration && linux

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestCommandMode_InARealBox(t *testing.T) {
	f := newRealCommandFixture(t)
	outside := filepath.Join(filepath.Dir(f.project), "neighbour")
	require.NoError(t, os.WriteFile(outside, []byte("host-only"), 0o600))
	end := f.run(t, environment.Command{
		Program:     "bash",
		Script:      `pwd; id -u; ls /sys/class/net; test ! -e "$OUTSIDE" && echo hidden; touch made; exit 9`,
		Environment: map[string]string{"OUTSIDE": outside},
	})
	require.NoError(t, end.err)
	assert.Equal(t, 9, end.status, end.stderr)
	assert.Equal(t, f.project+"\n"+strconv.Itoa(os.Getuid())+"\nlo\nhidden\n", end.stdout)
	assert.FileExists(t, filepath.Join(f.project, "made"))
	assert.Empty(t, f.running(t), "the last one out stops the box")

	end = f.run(t, environment.Command{Program: "python3", Script: "print('python')"})
	require.NoError(t, end.err)
	assert.Equal(t, "python\n", end.stdout, end.stderr)

	end = f.run(t, environment.Command{Program: "node", Script: "1"})
	require.ErrorContains(t, end.err, "find node in the project's box")
	require.ErrorContains(t, end.err, "executable not found: node")

	end = f.run(t, environment.Command{Program: "bash", Script: "setsid sleep 300 & sudo setsid sleep 301 & echo left"})
	require.NoError(t, end.err)
	assert.Equal(t, "left\n", end.stdout)
	assert.Empty(t, f.running(t))
}

func TestCommandMode_CancelInARealBox(t *testing.T) {
	f := newRealCommandFixture(t)
	tree := sessionwire.Tree{ProjectID: 3, WorkDir: f.project}
	started := func(name string) func() bool {
		return func() bool {
			_, err := os.Stat(filepath.Join(f.project, name))
			return err == nil
		}
	}
	launch := func(ctx context.Context, name string) <-chan error {
		done := make(chan error, 1)
		go func() {
			_, err := f.service.RunCommand(ctx, tree, strings.Repeat("t", 64), environment.Command{
				Program: "bash", Script: "setsid sleep " + name + " & touch " + name + "; wait",
			}, os.Stderr, os.Stderr)
			done <- err
		}()
		return done
	}
	first, cancelFirst := context.WithCancel(t.Context())
	defer cancelFirst()
	second, cancelSecond := context.WithCancel(t.Context())
	defer cancelSecond()
	firstDone := launch(first, "3001")
	require.Eventually(t, started("3001"), 40*time.Second, 50*time.Millisecond)
	secondDone := launch(second, "3002")
	require.Eventually(t, started("3002"), 40*time.Second, 50*time.Millisecond)
	cancelFirst()
	require.ErrorIs(t, <-firstDone, context.Canceled)
	processes := realBoxDocker(t, "top", f.running(t), "-eo", "pid,args")
	assert.NotContains(t, processes, "sleep 3001")
	assert.Contains(t, processes, "sleep 3002")
	cancelSecond()
	require.ErrorIs(t, <-secondDone, context.Canceled)
	assert.Empty(t, f.running(t))
}

func newRealCommandFixture(t *testing.T) *commandFixture {
	t.Helper()
	t.Setenv("DOCKER_HOST", "unix:///var/run/docker.sock")
	image, err := exec.Command("docker", "image", "inspect", "buildpack-deps:noble-scm").CombinedOutput()
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("box image required: %v: %s", err, image)
		}
		t.Skipf("box image unavailable: %v: %s", err, image)
	}
	base := t.TempDir()
	f := &commandFixture{home: filepath.Join(base, "home"), project: filepath.Join(base, "a, b")}
	require.NoError(t, os.Mkdir(f.home, 0o700))
	require.NoError(t, os.Mkdir(f.project, 0o700))
	t.Setenv("HOME", f.home)
	t.Cleanup(func() {
		filter := "label=coagent.home=" + filepath.Join(f.home, ".coagent")
		for name := range strings.FieldsSeq(realBoxDocker(t, "ps", "--all", "--quiet", "--filter", filter)) {
			realBoxDocker(t, "rm", "--force", name)
		}
		for name := range strings.FieldsSeq(realBoxDocker(t, "volume", "ls", "--quiet", "--filter", filter)) {
			realBoxDocker(t, "volume", "rm", name)
		}
	})
	f.service = environment.New(nil, nil)
	require.NoError(t, f.service.PrepareBoxes(t.Context()))
	return f
}

func (f *commandFixture) running(t *testing.T) string {
	t.Helper()
	return realBoxDocker(t, "ps", "--quiet", "--filter", "label=coagent.home="+filepath.Join(f.home, ".coagent"))
}
