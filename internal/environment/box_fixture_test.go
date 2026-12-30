package environment

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

type boxFixture struct {
	service *svc
	state   string
	folder  string
	home    string
	box     *box
}

func newBoxFixture(t *testing.T) *boxFixture {
	t.Helper()
	base := t.TempDir()
	f := &boxFixture{
		state:  filepath.Join(base, "engine"),
		folder: filepath.Join(base, "project"),
		home:   filepath.Join(base, "home"),
	}
	for _, path := range []string{f.state, f.folder, f.home} {
		require.NoError(t, os.Mkdir(path, 0o700))
	}
	docker, err := filepath.Abs("testdata")
	require.NoError(t, err)
	t.Setenv("PATH", docker+":"+os.Getenv("PATH"))
	t.Setenv("COAGENT_FAKE_DOCKER", f.state)
	t.Setenv("HOME", f.home)
	f.service = New(nil, nil).(*svc)
	require.NoError(t, f.service.PrepareBoxes(t.Context()))
	f.box, err = f.service.projectBox(f.ref())
	require.NoError(t, err)
	return f
}

func (f *boxFixture) tree() sessionwire.Tree {
	return sessionwire.Tree{ProjectID: 7, WorkDir: f.folder}
}

func (f *boxFixture) ref() BoxRef {
	return BoxRef{ProjectID: 7, WorkDir: f.folder}
}

func (f *boxFixture) enter(t *testing.T) {
	t.Helper()
	release, err := f.box.enter(t.Context())
	require.NoError(t, err)
	release()
}

func (f *boxFixture) start(t *testing.T, script string) *boxAgent {
	t.Helper()
	a := f.service.StartAgent(f.tree(), "sh:"+script).(*boxAgent)
	t.Cleanup(func() {
		for _, name := range []string{"hold-create", "hold-stop", "hold-exec", "fail-end"} {
			_ = os.Remove(filepath.Join(f.state, name))
		}
		a.Kill()
		boxDone(t, a)
	})
	return a
}

func boxStarted(t *testing.T, a Agent) {
	t.Helper()
	select {
	case <-a.Started():
	case <-a.Done():
		t.Fatalf("agent ended before start: %v", a.Err())
	case <-time.After(5 * time.Second):
		t.Fatal("agent did not start")
	}
}

func boxDone(t *testing.T, a Agent) {
	t.Helper()
	select {
	case <-a.Done():
	case <-time.After(20 * time.Second):
		t.Fatal("agent did not end")
	}
}

func (f *boxFixture) marker(t *testing.T, name, value string) string {
	t.Helper()
	path := filepath.Join(f.state, name)
	require.NoError(t, os.WriteFile(path, []byte(value), 0o600))
	return path
}

func (f *boxFixture) calls(t *testing.T, command string) [][]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.state, "calls"))
	require.NoError(t, err)
	var calls [][]string
	for line := range strings.Lines(string(data)) {
		if !strings.HasSuffix(line, "\n") {
			break
		}

		var args []string
		require.NoError(t, json.Unmarshal([]byte(line), &args))
		if len(args) > 0 && args[0] == command {
			calls = append(calls, args)
		}
	}
	return calls
}

func (f *boxFixture) count(t *testing.T, command string) int {
	t.Helper()
	return len(f.calls(t, command))
}

func (f *boxFixture) docker(t *testing.T, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	require.NoError(t, err, "%s", out)
	return strings.TrimSpace(string(out))
}

func (f *boxFixture) waitCall(t *testing.T, command, argument string) {
	t.Helper()
	require.Eventually(t, func() bool {
		return slices.ContainsFunc(f.calls(t, command), func(args []string) bool {
			return argument == "" || slices.Contains(args, argument)
		})
	}, 5*time.Second, 10*time.Millisecond)
}

func boxQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
