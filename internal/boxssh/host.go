package boxssh

import (
	"context"
	"os/exec"
	"syscall"

	"github.com/pilat/coagent/internal/procexec"
)

// hostSSH kills the whole group, because a jump host is a second ssh.
func hostSSH(ctx context.Context, arguments ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "ssh", arguments...)
	cmd.Dir = "/"
	// BatchMode does not reach the ssh of a jump host.
	cmd.Env = append(cmd.Environ(), "SSH_ASKPASS_REQUIRE=never")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }

	return procexec.Unprivileged(cmd)
}
