//go:build integration && linux

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/coagenthome"
)

type processLogs struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

type processDaemon struct {
	command *exec.Cmd
	pid     int
	done    chan struct{}
	err     error
}

type processFixtureOptions struct {
	emptyOperatorRules bool
	startDaemon        func(t *testing.T, command *exec.Cmd)
}

type processFixture struct {
	binary   string
	base     string
	home     string
	project  string
	boxed    bool
	provider *processProvider
	daemon   *processDaemon
	client   *connect.Client
	sessions coagentv1connect.SessionServiceClient
	outputs  coagentv1connect.OutputServiceClient
	cursors  map[int64]int64
	rows     map[int64][]*coagentv1.OutputRow
	owned    map[int]bool
	logs     *processLogs
	launch   func(t *testing.T, command *exec.Cmd)
}

func newProcessFixture(t *testing.T, boxed bool, options ...processFixtureOptions) *processFixture {
	t.Helper()
	base, err := os.MkdirTemp("/tmp", "coagent-e2e-")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(base)) })
	binary := buildBinary(t)
	f := &processFixture{
		binary:   binary,
		base:     base,
		home:     filepath.Join(base, "home"),
		project:  filepath.Join(base, "project"),
		boxed:    boxed,
		provider: newProcessProvider(t),
		cursors:  make(map[int64]int64),
		rows:     make(map[int64][]*coagentv1.OutputRow),
		owned:    make(map[int]bool),
		logs:     &processLogs{},
	}
	var option processFixtureOptions
	if len(options) != 0 {
		option = options[0]
	}
	f.launch = option.startDaemon
	require.NoError(t, os.MkdirAll(f.project, 0o700))
	require.NoError(t, os.MkdirAll(f.home, 0o700))
	token, apiBlock := localAPIE2EToken(t, binary, f.home)
	document := processConfigDocument(f, option.emptyOperatorRules)
	dir := filepath.Join(f.home, coagenthome.DirName)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, coagenthome.ConfigFileName), []byte(document+apiBlock), 0o600))
	require.NoError(
		t,
		os.WriteFile(filepath.Join(dir, coagenthome.SecretsFileName), []byte("PROBE_KEY=test-key\n"), 0o600),
	)
	f.client = localAPIE2EClient(t, filepath.Join(dir, coagenthome.APISocketFileName), token)
	f.sessions = coagentv1connect.NewSessionServiceClient(f.client)
	f.outputs = coagentv1connect.NewOutputServiceClient(f.client)
	t.Cleanup(func() { f.cleanup(t) })

	return f
}

func processConfigDocument(f *processFixture, emptyOperatorRules bool) string {
	document := strings.Replace(fmt.Sprintf(catalogDropConfig, f.provider.server.URL),
		"  - id: vendor/dropped\n    provider: fake\n", "", 1)
	if !f.boxed {
		return document
	}
	if emptyOperatorRules {
		return strings.Replace(document, "enabled: false", "enabled: true", 1)
	}
	document = strings.Replace(document, "enabled: false", "enabled: true\n  rules:\n    - deny: ~/.coagent", 1)
	return document + fmt.Sprintf(
		"  projects:\n    %q:\n      rules:\n        - allow: ~/.coagent/agent.sock\n",
		f.project,
	)
}

func (f *processFixture) start(t *testing.T) {
	t.Helper()
	f.startWithTerminal(t, nil)
}

func (f *processFixture) startWithTerminal(t *testing.T, terminal *os.File) {
	t.Helper()
	inherited := processInheritedFile(t, f)
	defer inherited.Close()

	command := exec.Command(f.binary, "daemon")
	command.Dir = f.base
	command.Env = isolatedProcessEnv(os.Environ(), f.home)
	if terminal != nil {
		command.Stdin = terminal
		command.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	}
	command.Stdout = f.logs
	command.Stderr = f.logs
	command.WaitDelay = 5 * time.Second
	if f.launch == nil {
		require.NoError(t, command.Start())
	} else {
		f.launch(t, command)
	}
	d := &processDaemon{
		command: command,
		done:    make(chan struct{}),
	}
	f.daemon = d
	go func() {
		d.err = command.Wait()
		close(d.done)
	}()
	control := filepath.Join(f.home, coagenthome.DirName, coagenthome.SocketFileName)
	require.Eventually(t, func() bool {
		select {
		case <-d.done:
			require.NoError(t, d.err, "%s", f.logs.String())
			return false
		default:
		}
		status, ok := tryStatus(control)
		if ok && status.GetModelCount() == 1 {
			d.pid = int(status.GetPid())
			return true
		}
		return false
	}, 20*time.Second, 20*time.Millisecond, "daemon did not start: %s", f.logs.String())
	waitForLocalAPIE2E(t, filepath.Join(f.home, coagenthome.DirName, coagenthome.APISocketFileName))
}

func (f *processFixture) root(t *testing.T, workDir string) int64 {
	t.Helper()
	if workDir == "" {
		workDir = f.project
	}
	require.NoError(t, os.MkdirAll(workDir, 0o700))
	response, err := f.sessions.CreateSession(t.Context(), &coagentv1.CreateSessionRequest{
		WorkDir: workDir,
		Model:   "vendor/kept",
	})
	require.NoError(t, err)
	return response.GetSessionId()
}

func (f *processFixture) send(t *testing.T, id int64, text string) {
	t.Helper()
	timeout := 10 * time.Second
	if text == "/stop" {
		timeout = 45 * time.Second
	}
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	_, err := f.sessions.SendInput(ctx, &coagentv1.SendInputRequest{
		SessionId:      id,
		Text:           text,
		IdempotencyKey: fmt.Sprintf("input-%d-%d", id, time.Now().UnixNano()),
	})
	require.NoError(t, err, "%s", f.logs.String())
}

func (f *processFixture) idle(t *testing.T, id int64) {
	t.Helper()
	require.Eventually(t, func() bool {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		response, err := f.sessions.GetTurnOutcome(ctx, &coagentv1.GetTurnOutcomeRequest{SessionId: id})
		require.NoError(t, err)
		return response.GetOver()
	}, 10*time.Second, 10*time.Millisecond, "turn did not finish")
}

func (f *processFixture) await(t *testing.T, id int64, want string) *coagentv1.OutputRow {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Second)
	defer cancel()
	stream, err := f.outputs.TailOutput(ctx, &coagentv1.TailOutputRequest{
		SessionId: id,
		AfterId:   f.cursors[id],
	})
	require.NoError(t, err)
	defer stream.Close()
	for {
		event, err := stream.Receive()
		require.NoError(t, err, "waiting for %q, rows=%v; daemon=%s", want, f.rows[id], f.logs.String())
		row := event.GetOutput()
		if row == nil {
			continue
		}
		f.cursors[id] = row.GetId()
		f.rows[id] = append(f.rows[id], row)
		if strings.Contains(row.GetContent(), want) {
			return row
		}
		if strings.Contains(row.GetContent(), "Session error:") {
			t.Fatalf("unexpected session error: %s; daemon=%s", row.GetContent(), f.logs.String())
		}
	}
}

func (f *processFixture) processes(t *testing.T, id int64) []*coagentv1.BackgroundProcess {
	t.Helper()
	response, err := f.sessions.ListBackgroundProcesses(t.Context(), &coagentv1.ListBackgroundProcessesRequest{
		SessionId: id,
		Limit:     100,
	})
	require.NoError(t, err)
	return response.GetProcesses()
}

func (f *processFixture) stopped(t *testing.T, id int64) bool {
	t.Helper()
	response, err := f.sessions.ListSessionDetails(t.Context(), &coagentv1.ListSessionDetailsRequest{})
	require.NoError(t, err)
	for _, session := range response.GetSessions() {
		if session.GetId() == id {
			return session.GetStatus() == "stopped"
		}
	}
	return false
}

func (l *processLogs) Write(data []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buffer.Write(data)
}

func (l *processLogs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	text := l.buffer.String()
	return text[max(0, len(text)-16000):]
}
