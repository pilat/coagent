//go:build integration && linux

package environment

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/egress"
	"github.com/pilat/coagent/internal/sessionwire"
)

type engineFixture struct {
	service *svc
	base    string
	home    string
	folder  string
	box     *box
}

func fTree(f *engineFixture) sessionwire.Tree {
	return sessionwire.Tree{ProjectID: 7, WorkDir: f.folder}
}

func (f *engineFixture) ref() BoxRef {
	return BoxRef{ProjectID: 7, WorkDir: f.folder}
}

func requireBoxImage(t *testing.T) {
	t.Helper()
	t.Setenv("DOCKER_HOST", "unix:///var/run/docker.sock")
	out, err := exec.Command("docker", "image", "inspect", config.BoxConfig{}.ImageName()).CombinedOutput()
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("box image required: %v: %s", err, out)
		}
		t.Skipf("box image unavailable: %v: %s", err, out)
	}
}

func newEngineFixture(t *testing.T, files ...map[string][]byte) *engineFixture {
	t.Helper()
	requireBoxImage(t)
	boxFiles := engineBoxFiles(t)
	if len(files) != 0 {
		boxFiles = files[0]
	}
	f := &engineFixture{base: t.TempDir(), service: New(nil, boxFiles).(*svc)}
	f.home = filepath.Join(f.base, "home")
	f.folder = filepath.Join(f.base, "projects", "a, b")
	require.NoError(t, os.MkdirAll(f.home, 0o700))
	require.NoError(t, os.MkdirAll(f.folder, 0o700))
	t.Setenv("HOME", f.home)
	require.NoError(t, f.service.PrepareBoxes(t.Context()))
	var err error
	f.box, err = f.service.projectBox(f.ref())
	require.NoError(t, err)
	t.Cleanup(func() {
		filter := "label=" + boxHomeLabel + "=" + filepath.Join(f.home, coagenthome.DirName)
		for name := range strings.FieldsSeq(f.docker(t, "ps", "--all", "--quiet", "--filter", filter)) {
			f.docker(t, "rm", "--force", name)
		}
		for name := range strings.FieldsSeq(f.docker(t, "volume", "ls", "--quiet", "--filter", filter)) {
			f.docker(t, "volume", "rm", name)
		}
		assert.Empty(t, f.docker(t, "ps", "--all", "--quiet", "--filter", filter))
		assert.Empty(t, f.docker(t, "volume", "ls", "--quiet", "--filter", filter))
	})
	return f
}

func engineBoxFiles(t *testing.T) map[string][]byte {
	t.Helper()
	proxy, err := egress.New(nil, egress.Identity{}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, proxy.Close()) })
	return proxy.BoxFiles()
}

func (f *engineFixture) docker(t *testing.T, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	require.NoError(t, err, "docker %q: %s", args, out)
	return strings.TrimSpace(string(out))
}

func (f *engineFixture) shell(t *testing.T, command string) string {
	t.Helper()
	return f.docker(t, "exec", "--user", engineUser(), f.box.name, "sh", "-c", command)
}

func (f *engineFixture) start(t *testing.T, script string) Agent {
	t.Helper()
	a := f.service.StartAgent(sessionwire.Tree{ProjectID: 7, WorkDir: f.folder}, "sh:"+script)
	t.Cleanup(func() {
		a.Kill()
		select {
		case <-a.Done():
		case <-time.After(45 * time.Second):
			t.Error("owned box agent did not end")
		}
	})
	select {
	case <-a.Started():
	case <-a.Done():
		t.Fatalf("box agent ended before launch: %v", a.Err())
	case <-time.After(30 * time.Second):
		t.Fatal("box agent did not launch")
	}
	return a
}

func engineDone(t *testing.T, a Agent) {
	t.Helper()
	select {
	case <-a.Done():
	case <-time.After(45 * time.Second):
		t.Fatal("box agent did not end")
	}
}

func engineQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
