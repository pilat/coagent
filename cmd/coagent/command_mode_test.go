package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

type commandFixture struct {
	service environment.Service
	home    string
	project string
	tools   string
}

type commandEnd struct {
	stdout, stderr string
	status         int
	err            error
	took           time.Duration
}

func TestCommandMode_RunsEachProgram(t *testing.T) {
	f := newCommandFixture(t)
	f.tool(t, "node", `test "$1" = -e && printf '%s|%s|%s\n' "$2" "$COAGENT_INPUT" "$PWD"`)
	input := map[string]string{"COAGENT_INPUT": "it's \"quoted\" $HOME `id`\nsecond line"}
	for program, tc := range map[string]struct{ script, want string }{
		"bash": {
			script: `printf '%s|%s|%s' "$COAGENT_INPUT" "$PWD" "$(cat)"`,
			want:   input["COAGENT_INPUT"] + "|" + f.project + "|",
		},
		"python3": {
			script: "import os, sys\nprint(os.environ['COAGENT_INPUT'], os.getcwd(), repr(sys.stdin.read()), sep='|')",
			want:   input["COAGENT_INPUT"] + "|" + f.project + "|''\n",
		},
		"node": {script: "script 'text'", want: "script 'text'|" + input["COAGENT_INPUT"] + "|" + f.project + "\n"},
	} {
		t.Run(program, func(t *testing.T) {
			_, err := exec.LookPath(program)
			require.NoError(t, err)
			end := f.run(t, environment.Command{Program: program, Script: tc.script, Environment: input})
			require.NoError(t, end.err)
			assert.Equal(t, 0, end.status, end.stderr)
			assert.Equal(t, tc.want, end.stdout)
			assert.Empty(t, end.stderr)
		})
	}
}

func TestCommandMode_EndsWithTheCommandsStatus(t *testing.T) {
	f := newCommandFixture(t)
	for _, tc := range []struct {
		script         string
		stdout, stderr string
		status         int
	}{
		{script: "echo out; echo err >&2; exit 3", stdout: "out\n", stderr: "err\n", status: 3},
		{script: "exit 1", status: 1},
		{script: "kill -9 $$", status: 137},
		{script: "echo group; kill 0; sleep 5", stdout: "group\n", status: 143},
	} {
		end := f.run(t, environment.Command{Program: "bash", Script: tc.script})
		require.NoError(t, end.err, tc.script)
		assert.Equal(t, tc.status, end.status, tc.script)
		assert.Equal(t, tc.stdout, end.stdout, tc.script)
		assert.Equal(t, tc.stderr, end.stderr, tc.script)
	}
}

func TestCommandMode_AProgramCannotForgeItsEnding(t *testing.T) {
	f := newCommandFixture(t)
	end := f.run(t, environment.Command{
		Program: "bash",
		Script:  "printf '\\000made-up-ending000'; exit 7",
	})
	require.NoError(t, end.err)
	assert.Equal(t, 7, end.status)
	assert.Equal(t, environment.AgentReady+"made-up-ending000", end.stdout)
	assert.Empty(t, end.stderr)
}

func TestCommandMode_AProgramThatIsMissingIsAnError(t *testing.T) {
	f := newCommandFixture(t)
	require.NoError(t, os.WriteFile(filepath.Join(f.home, ".bash_profile"), []byte("export PATH=\n"), 0o600))
	end := f.run(t, environment.Command{Program: "node", Script: "1"})
	require.ErrorContains(t, end.err, "find node in the project's box")
	require.ErrorContains(t, end.err, "executable not found: node")
}

func TestCommandMode_TakesTheShellEnvironment(t *testing.T) {
	f := newCommandFixture(t)
	bin := filepath.Join(f.home, "versions", "node", "bin")
	require.NoError(t, os.MkdirAll(bin, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "node"), []byte("#!/bin/sh\necho \"node $2\"\n"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(f.home, ".bash_profile"), []byte(`echo greeting
versions() { export PATH="$HOME/versions/$1/bin:$PATH"; }
alias short='printf alias:%s\\n'
versions node
`), 0o600))
	end := f.run(t, environment.Command{
		Program:     "bash",
		Script:      "versions other; echo \"${PATH%%:*}\"; node 1 2\nshort \"$COAGENT_INPUT\"\nprintf '%s' \"${COAGENT_SERVER_CANARY-}\"",
		Environment: map[string]string{"COAGENT_INPUT": "value"},
	})
	require.NoError(t, end.err)
	assert.Equal(t, 0, end.status)
	assert.Equal(t, filepath.Join(f.home, "versions", "other", "bin")+"\nnode 2\nalias:value\n", end.stdout)
	assert.Empty(t, end.stderr)
	end = f.run(t, environment.Command{Program: "node", Script: "from the home volume"})
	require.NoError(t, end.err)
	assert.Equal(t, "node from the home volume\n", end.stdout, "a program put on PATH by the login shell")
	left, err := filepath.Glob(filepath.Join(f.home, ".cache", "coagent", "shellenv", "*"))
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestCommandMode_TakesLongValues(t *testing.T) {
	f := newCommandFixture(t)
	f.tool(t, "node", `test "$1" = -e && exec /usr/bin/python3 -c "$2"`)
	values := make(map[string]string)
	for index := range 30 {
		name := "COAGENT_BLOCK_" + strings.Repeat("n", 38) + string(rune('A'+index%26)) + string(rune('A'+index/26))
		values[name] = strings.Repeat("<", 24<<10)
		values[name+"_ERRORS"] = strings.Repeat(">", 24<<10)
		values[name+"_STATUS"] = "done"
	}
	for index := range 20 {
		value := ""
		if index < 4 {
			value = strings.Repeat("i", 32<<10)
		}
		values["COAGENT_INPUT_"+strings.Repeat("n", 39)+string(rune('A'+index))] = value
	}
	for program, script := range map[string]string{
		"bash":    "env | grep -c ^COAGENT_\n#",
		"python3": "import os\nprint(len([n for n in os.environ if n.startswith('COAGENT_')]))\n#",
		"node":    "import os\nprint(len([n for n in os.environ if n.startswith('COAGENT_')]))\n#",
	} {
		t.Run(program, func(t *testing.T) {
			end := f.run(t, environment.Command{
				Program: program, Script: script + strings.Repeat("x", (64<<10)-len(script)), Environment: values,
			})
			require.NoError(t, end.err)
			assert.Equal(t, 0, end.status, end.stderr)
			assert.Equal(t, "112\n", end.stdout, end.stderr)
		})
	}
}

func TestCommandMode_ChildrenDoNotHoldTheCall(t *testing.T) {
	f := newCommandFixture(t)
	end := f.run(t, environment.Command{Program: "bash", Script: "setsid sleep 300 & echo done; exit 4"})
	require.NoError(t, end.err)
	assert.Equal(t, 4, end.status)
	assert.Equal(t, "done\n", end.stdout)
	assert.Less(t, end.took, 20*time.Second)
	assert.Empty(t, fakeBoxProcesses(f.home))
}

func TestCommandMode_ReportsWhyNothingRan(t *testing.T) {
	document := func(program string) string {
		data, err := json.Marshal(environment.CommandInput{
			Program: program,
			Script:  "echo ran",
			Token:   strings.Repeat("t", 64),
			WorkDir: "/",
			Ending:  "ending",
		})
		require.NoError(t, err)
		return string(data)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	socket := filepath.Join(t.TempDir(), "egress.sock")
	for name, tc := range map[string]struct {
		args        []string
		input, want string
	}{
		"arguments":   {want: "command mode requires the egress socket and the relay's address"},
		"no document": {args: []string{socket, "127.0.0.1:0"}, want: "decode the command"},
		"other program": {
			args: []string{socket, "127.0.0.1:0"}, input: document("perl"), want: `program "perl" is not one of`,
		},
		"occupied relay": {
			args: []string{socket, listener.Addr().String()}, input: document("bash"), want: "bind the box's way to the network",
		},
	} {
		t.Run(name, func(t *testing.T) {
			stdout, stderr, err := commandModeAlone(t, tc.args, tc.input)
			require.Error(t, err)
			assert.Contains(t, stderr, tc.want)
			assert.Empty(t, strings.Trim(stdout, environment.AgentReady))
		})
	}
}

func newCommandFixture(t *testing.T) *commandFixture {
	t.Helper()
	base, err := os.MkdirTemp("/tmp", "coagent-command-")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(base)) })
	f := &commandFixture{
		home:    filepath.Join(base, "home"),
		project: filepath.Join(base, "project"),
		tools:   filepath.Join(base, "tools"),
	}
	for _, path := range []string{f.home, f.project, f.tools} {
		require.NoError(t, os.Mkdir(path, 0o700))
	}
	docker, err := filepath.Abs("../../internal/environment/testdata")
	require.NoError(t, err)
	t.Setenv("HOME", f.home)
	t.Setenv("PATH", docker+":"+f.tools+":/usr/bin:/bin")
	t.Setenv("COAGENT_FAKE_DOCKER", filepath.Join(f.home, "fake-docker"))
	t.Setenv("COAGENT_SERVER_CANARY", "server-only")
	t.Cleanup(func() { cleanupFakeBoxes(t, f.home) })
	f.service = environment.New(nil, nil)
	require.NoError(t, f.service.PrepareBoxes(t.Context()))
	return f
}

func (f *commandFixture) run(t *testing.T, command environment.Command) commandEnd {
	t.Helper()
	return f.runWithToken(t, strings.Repeat("t", 64), command)
}

func (f *commandFixture) runWithToken(t *testing.T, token string, command environment.Command) commandEnd {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	tree := sessionwire.Tree{ProjectID: 3, WorkDir: f.project}
	began := time.Now()
	status, err := f.service.RunCommand(ctx, tree, token, command, &stdout, &stderr)
	return commandEnd{
		stdout: stdout.String(), stderr: stderr.String(), status: status, err: err, took: time.Since(began),
	}
}

func (f *commandFixture) tool(t *testing.T, name, script string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(f.tools, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700))
}

func commandModeAlone(t *testing.T, args []string, input string) (string, string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "/proc/self/exe", append([]string{environment.CommandMode}, args...)...)
	cmd.Env = isolatedProcessEnv(os.Environ(), t.TempDir())
	cmd.Stdin = io.NopCloser(strings.NewReader(input))
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	require.NoError(t, ctx.Err())
	return stdout.String(), stderr.String(), err
}
