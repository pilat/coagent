//go:build integration && linux

package main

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

	"github.com/pilat/coagent/api/coagent/v1"
)

func TestHarnessE2E_ARealBoxTakesATurn(t *testing.T) {
	f := newRealBoxFixture(t)
	f.start(t)
	file := filepath.Join(f.project, "written.txt")
	f.provider.set(func(request processModelRequest) processModelReply {
		if _, ok := request.result("box-write"); !ok {
			return processCall("box-write", "write", map[string]any{"file_path": file, "content": "real box\n"})
		}
		if _, ok := request.result("box-command"); !ok {
			return processCall("box-command", "bash", map[string]any{
				"command": "test -s " + processQuote(file) + "; printf 'box-command-ok\\n'", "timeout": 9000,
			})
		}
		return processModelReply{Text: "real-box-complete"}
	})
	id := f.root(t, "")
	f.send(t, id, "e2e:real-box")
	f.await(t, id, "real-box-complete")
	f.idle(t, id)
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, "real box\n", string(data))
	response, err := f.sessions.GetToolCall(t.Context(), &coagentv1.GetToolCallRequest{
		SessionId: id, ToolCallId: "box-command", MaxBytes: 8192,
	})
	require.NoError(t, err)
	assert.Contains(t, response.GetResult(), "box-command-ok")
	f.send(t, id, "/stop")
	f.await(t, id, "⏸️ Session stopped")
}

func newRealBoxFixture(t *testing.T) *processFixture {
	t.Helper()
	t.Setenv("DOCKER_HOST", "unix:///var/run/docker.sock")
	image, err := exec.Command("docker", "image", "inspect", "buildpack-deps:noble-scm").CombinedOutput()
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("box image required: %v: %s", err, image)
		}
		t.Skipf("box image unavailable: %v: %s", err, image)
	}
	f := newProcessFixture(t, processFixtureOptions{realEngine: true})
	t.Cleanup(func() {
		f.stop(t)
		filter := "label=coagent.home=" + filepath.Join(f.home, ".coagent")
		for name := range strings.FieldsSeq(realBoxDocker(t, "ps", "--all", "--quiet", "--filter", filter)) {
			realBoxDocker(t, "rm", "--force", name)
		}
		for name := range strings.FieldsSeq(realBoxDocker(t, "volume", "ls", "--quiet", "--filter", filter)) {
			realBoxDocker(t, "volume", "rm", name)
		}
		containers := realBoxDocker(t, "ps", "--all", "--quiet", "--filter", filter)
		volumes := realBoxDocker(t, "volume", "ls", "--quiet", "--filter", filter)
		assert.Empty(t, containers)
		assert.Empty(t, volumes)
		t.Logf("Docker cleanup %s: containers=%q volumes=%q", filter, containers, volumes)
	})

	return f
}

func realBoxDocker(t *testing.T, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	require.NoError(t, err, "docker %q: %s", args, out)
	return strings.TrimSpace(string(out))
}
