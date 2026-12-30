package environment

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/pilat/coagent/internal/procexec"
)

// dockerTimeout keeps an engine that does not answer from holding a session's end.
const dockerTimeout = 30 * time.Second

// docker runs the operator's docker command line tool as a plain child of the server.
type docker struct {
	checkTimeout time.Duration
}

func (d docker) inspectionTimeout() time.Duration {
	if d.checkTimeout > 0 {
		return d.checkTimeout
	}

	return dockerTimeout
}

func (docker) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Dir = "/"

	return procexec.Unprivileged(cmd)
}

func (d docker) call(ctx context.Context, args ...string) (string, error) {
	cmd := d.command(ctx, args...)

	var stdout, stderr bytes.Buffer

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = 5 * time.Second

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}

	return strings.TrimSpace(stdout.String()), nil
}

// finish runs a call that must complete although its caller was cancelled.
func (d docker) finish(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dockerTimeout)
	defer cancel()

	return d.call(ctx, args...)
}

// stop returns once nothing in the containers runs any more; a stopped container is no error.
func (d docker) stop(ctx context.Context, containers ...string) error {
	_, err := d.finish(ctx, append([]string{"stop", "-t", "0"}, containers...)...)

	return err
}

// dockerMount quotes the fields, because a folder name may hold a comma.
func dockerMount(fields ...string) string {
	var line strings.Builder

	writer := csv.NewWriter(&line)
	_ = writer.Write(fields) // A strings.Builder accepts every write.
	writer.Flush()

	return "--mount=" + strings.TrimSuffix(line.String(), "\n")
}
