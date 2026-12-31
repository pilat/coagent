package main

import (
	"bytes"
	"context"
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

func TestCommandMode_DataStaysData(t *testing.T) {
	f := newCommandFixture(t)
	const canary = "data-canary"
	value := canary + " $(touch executed) `touch executed` ${HOME} \\ \\n %s ' \" '\\'' ;&|<>*?~!#\n" +
		"\nпривет, 世界 \u2028 é e\u0301 \x01\x1b[0m\ttab\r\nlast\n\n"
	for program, script := range map[string]string{
		"bash":    `printf '%s' "$COAGENT_INPUT"; touch running; while [ ! -e release ]; do sleep 0.02; done`,
		"python3": "import os, sys, time\nsys.stdout.buffer.write(os.environb[b'COAGENT_INPUT'])\nsys.stdout.flush()\nopen('running', 'w').close()\nwhile not os.path.exists('release'): time.sleep(0.02)",
	} {
		t.Run(program, func(t *testing.T) {
			_, err := exec.LookPath(program)
			require.NoError(t, err)
			checkDataStaysData(t, f, environment.Command{
				Program: program, Script: script, Environment: map[string]string{"COAGENT_INPUT": value},
			}, canary)
		})
	}
}

func checkDataStaysData(t *testing.T, f *commandFixture, command environment.Command, canary string) {
	t.Helper()
	running := filepath.Join(f.project, "running")
	release := filepath.Join(f.project, "release")
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	done := make(chan error, 1)
	go func() {
		_, err := f.service.RunCommand(ctx, sessionwire.Tree{ProjectID: 3, WorkDir: f.project},
			strings.Repeat("t", 64), command, &stdout, &stderr)
		done <- err
	}()
	seen := 0
	for exists := false; !exists && ctx.Err() == nil; {
		_, err := os.Stat(running)
		exists = err == nil
		seen += requireNoArgument(t, canary)
	}
	require.NoError(t, os.WriteFile(release, nil, 0o600))
	require.NoError(t, <-done, stderr.String())
	assert.Equal(t, command.Environment["COAGENT_INPUT"], stdout.String())
	assert.Positive(t, seen, "the entered command was never looked at")
	assert.NoFileExists(t, filepath.Join(f.project, "executed"))
	require.NoError(t, os.Remove(running))
	require.NoError(t, os.Remove(release))
}

func requireNoArgument(t *testing.T, text string) int {
	t.Helper()
	files, err := filepath.Glob("/proc/[0-9]*/cmdline")
	require.NoError(t, err)
	entered := 0
	for _, file := range files {
		arguments, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		require.NotContains(t, string(arguments), text, file)
		if strings.Contains(string(arguments), environment.CommandMode) {
			entered++
		}
	}
	return entered
}
