package git

import (
	"bytes"
	"context"
	"strings"
	"time"

	"github.com/pilat/coagent/internal/procexec"
)

// probeWaitDelay bounds the pipe-drain grace after a probe kill: the
// 10s network drain is disproportionate for a five-second local probe.
const probeWaitDelay = time.Second

// runProbe runs one read-only local git command through the client's runner.
// Stdout is the parsed input; stderr is classification-only and must never reach callers.
func (c *client) runProbe(ctx context.Context, dir string, args ...string) (string, string, error) {
	cmd, err := c.command(ctx, dir, probeEnv(), probeArgs(args)...)
	if err != nil {
		return "", "", err
	}
	defer procexec.CloseExtraFiles(cmd)

	cmd.WaitDelay = probeWaitDelay

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()

	return stdout.String(), stderr.String(), err
}

// probeArgs turns off what session-writable repository config could start during a
// read; filter drivers have no such switch, so only the session's runner confines them.
func probeArgs(args []string) []string {
	return append([]string{"-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null"}, args...)
}

// probeEnv disables prompting and optional index writes and strips directory selectors: an
// inherited GIT_DIR/GIT_WORK_TREE would point the probes at another repository.
func probeEnv() []string {
	base := nonInteractiveGitEnv()
	env := make([]string, 0, len(base)+1)

	for _, kv := range base {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR":
			continue
		}

		env = append(env, kv)
	}

	return append(env, "GIT_OPTIONAL_LOCKS=0")
}
