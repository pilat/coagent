package git

import (
	"bytes"
	"context"
	"strings"
	"time"
)

// probeWaitDelay bounds the pipe-drain grace after a probe kill: the
// 10s network drain is disproportionate for a five-second local probe.
const probeWaitDelay = time.Second

// runProbe runs one read-only local git command for the client.
// Stdout is the parsed input; stderr is classification-only and must never reach callers.
func (c *client) runProbe(ctx context.Context, dir string, args ...string) (string, string, error) {
	cmd := c.command(ctx, dir, probeEnv(), args...)
	cmd.WaitDelay = probeWaitDelay

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()

	return stdout.String(), stderr.String(), err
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
