package bashsandbox

import (
	"context"
	"os"
	"os/exec"

	"github.com/pilat/coagent/internal/procexec"
)

func plainCommand(ctx context.Context, request procexec.Request) *exec.Cmd {
	path := request.Path
	if request.Image != nil {
		path = procexec.DescriptorPath(3)
	}

	cmd := exec.CommandContext(ctx, path, request.Args...)
	cmd.Dir = request.WorkDir

	cmd.Env = request.Env
	if request.Image != nil {
		cmd.ExtraFiles = []*os.File{request.Image}
		cmd.Args[0] = "coagent"
	}

	return procexec.Unprivileged(cmd)
}
