//go:build integration && linux

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/coagenthome"
)

func walkPrepare(t *testing.T, f *processFixture, value string) {
	t.Helper()
	home := filepath.Join(f.home, coagenthome.DirName)
	path := filepath.Join(home, coagenthome.ConfigFileName)
	document, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(string(document), "box: {}"))
	document = []byte(
		strings.Replace(string(document), "box: {}", "box:\n  secrets:\n    WALK_TOKEN: [example.com]", 1),
	)
	require.NoError(t, os.WriteFile(path, document, 0o600))
	secrets, err := os.OpenFile(filepath.Join(home, coagenthome.SecretsFileName), os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = secrets.WriteString("WALK_TOKEN=" + value + "\n")
	require.NoError(t, err)
	require.NoError(t, secrets.Close())
	folder := filepath.Join(home, "skills", "walk")
	for name, content := range map[string]string{
		"SKILL.md":       "---\ndescription: run the copied script\n---\nRun scripts/run.sh and read its reference.\n",
		"reference.md":   "skill reference text\n",
		"scripts/run.sh": "#!/bin/sh\ncat \"$(dirname \"$0\")/../reference.md\"\n",
	} {
		path := filepath.Join(folder, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o700))
	}
	require.NoError(t, os.WriteFile(filepath.Join(f.project, "mcp.py"), []byte(processMCPScript), 0o600))
}

func walkToolResult(t *testing.T, f *processFixture, id int64, call string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	response, err := f.sessions.GetToolCall(ctx, &coagentv1.GetToolCallRequest{
		SessionId: id, ToolCallId: call, MaxBytes: 32768,
	})
	require.NoError(t, err)
	require.Equal(
		t,
		coagentv1.ToolCallState_TOOL_CALL_STATE_COMPLETED,
		response.GetToolCall().GetState(),
		response.GetResult(),
	)
	require.Zero(t, response.GetOmittedResultBytes())

	return response.GetResult()
}

func (w *walkState) stop(t *testing.T) {
	t.Helper()
	f := w.fixture
	a, b := w.a, w.b
	f.send(t, a, "e2e:stop")
	processWaitFile(t, filepath.Join(f.project, "stop-ready"))
	filter := "label=coagent.home=" + filepath.Join(f.home, coagenthome.DirName)
	containers := strings.Fields(realBoxDocker(t, "ps", "--quiet", "--filter", filter))
	require.Len(t, containers, 1)
	require.Eventually(t, func() bool {
		return strings.Contains(realBoxDocker(t, "top", containers[0], "-eo", "pid,args"), "sleep 4711")
	}, 15*time.Second, 50*time.Millisecond, "the sleep did not start in the box")
	f.send(t, a, "/stop")
	f.await(t, a, "⏸️ Session stopped")
	require.Eventually(t, func() bool { return f.stopped(t, a) }, 10*time.Second, 20*time.Millisecond)
	require.Eventually(t, func() bool {
		return !strings.Contains(realBoxDocker(t, "top", containers[0], "-eo", "pid,args"), "sleep 4711")
	}, 15*time.Second, 50*time.Millisecond, "the stopped tree left sleep 4711 running")
	f.send(t, a, "e2e:after-stop")
	f.await(t, a, "new-agent-answered")
	f.idle(t, a)
	f.send(t, b, "e2e:other-after-stop")
	f.await(t, b, "other-unaffected")
	f.idle(t, b)
}

func (w *walkState) restart(t *testing.T) {
	t.Helper()
	f := w.fixture
	a, b := w.a, w.b
	f.send(t, a, "e2e:background")
	f.await(t, a, "background-confirmed")
	walkToolResult(t, f, a, "walk-background")
	var processID string
	require.Eventually(t, func() bool {
		for _, process := range f.processes(t, a) {
			if process.GetState() == "running" {
				processID = process.GetId()
				return true
			}
		}
		return false
	}, 10*time.Second, 20*time.Millisecond, "background process was not advertised")
	walkBackgroundOutput(t, f, a, processID, "running")
	f.signal(t, f.daemon.pid, syscall.SIGTERM)
	select {
	case <-f.daemon.done:
		require.NoError(t, f.daemon.err, "%s", f.logs.String())
	case <-time.After(30 * time.Second):
		t.Fatal("server did not stop within 30 seconds")
	}
	f.start(t)
	walkBackgroundOutput(t, f, a, processID, "interrupted")
	f.send(t, a, "e2e:restart")
	f.await(t, a, "restart-confirmed")
	f.idle(t, a)
	require.Contains(t, walkToolResult(t, f, a, "walk-restart"), "project payload")
	f.send(t, b, "e2e:package-after-restart")
	f.await(t, b, "package-survived")
	f.idle(t, b)
	require.Contains(t, walkToolResult(t, f, b, "walk-package-after-restart"), "walk-installed-ok")
}

func walkBackgroundOutput(t *testing.T, f *processFixture, id int64, process, state string) {
	t.Helper()
	require.Eventually(t, func() bool {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		response, err := f.sessions.GetBackgroundProcessOutput(ctx, &coagentv1.GetBackgroundProcessOutputRequest{
			SessionId: id, ProcessId: process, MaxBytes: 4096,
		})
		require.NoError(t, err)
		return response.GetProcess().GetState() == state &&
			strings.Contains(string(response.GetOutput()), "background-visible")
	}, 10*time.Second, 20*time.Millisecond, "background output/state %s was not served", state)
}

func (w *walkState) awaitTick(t *testing.T) {
	t.Helper()
	f := w.fixture
	id := w.c
	ctx, cancel := context.WithTimeout(t.Context(), 75*time.Second)
	defer cancel()
	stream, err := f.outputs.TailOutput(ctx, &coagentv1.TailOutputRequest{SessionId: id, AfterId: f.cursors[id]})
	require.NoError(t, err)
	defer stream.Close()
	for {
		event, err := stream.Receive()
		require.NoError(t, err, "schedule tick did not arrive: %s", f.logs.String())
		row := event.GetOutput()
		if row == nil {
			continue
		}
		f.cursors[id] = row.GetId()
		f.rows[id] = append(f.rows[id], row)
		require.NotContains(t, row.GetContent(), "Session error:")
		if row.GetContent() == "tick-confirmed" {
			return
		}
	}
}

func (w *walkState) kill(t *testing.T) {
	t.Helper()
	f := w.fixture
	id := w.c
	f.send(t, id, "/kill")
	ack := f.await(t, id, "Stopping session...")
	require.Equal(t, "Stopping session...", ack.GetContent())
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	stream, err := f.outputs.TailOutput(ctx, &coagentv1.TailOutputRequest{SessionId: id, AfterId: f.cursors[id]})
	require.NoError(t, err)
	defer stream.Close()
	cursor := f.cursors[id]
	closed := walkClosedOutput(func() *coagentv1.OutputRow {
		row := nextLocalAPIE2EOutput(t, stream, &cursor)
		f.cursors[id] = cursor
		f.rows[id] = append(f.rows[id], row)
		return row
	})
	require.Equal(t, coagentv1.OutputType_OUTPUT_TYPE_SESSION_CLOSED, closed.GetType())
	require.Equal(t, id, closed.GetSessionId())
}

func walkClosedOutput(next func() *coagentv1.OutputRow) *coagentv1.OutputRow {
	for {
		row := next()
		if row.GetType() == coagentv1.OutputType_OUTPUT_TYPE_SESSION_CLOSED {
			return row
		}
	}
}
