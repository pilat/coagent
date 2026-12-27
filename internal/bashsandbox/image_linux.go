//go:build linux

package bashsandbox

import (
	"context"
	"fmt"
	"os"
	"os/exec"

	"github.com/pilat/coagent/internal/procexec"
)

const imagePath = "/dev/coagent"

func (r *bubblewrapRunner) command(
	ctx context.Context,
	request procexec.Request,
	snapshot string,
) (*exec.Cmd, error) {
	environment, err := innerEnvironment(request.Env, request.WorkDir)
	if err != nil {
		return nil, err
	}

	path, err := r.commandPath(request)
	if err != nil {
		return nil, err
	}

	plan, mountFiles, err := r.prepareMounts(request.Image)
	if err != nil {
		return nil, err
	}

	args := request.Args

	if snapshot != "" {
		snapshotFile, err := os.Open(snapshot)
		if err != nil {
			for _, file := range mountFiles {
				_ = file.Close()
			}

			return nil, fmt.Errorf("open shell-env snapshot %q: %w", snapshot, err)
		}

		args = withSnapshotSource(args, 3+len(mountFiles))
		mountFiles = append(mountFiles, snapshotFile)
	}

	cmd := exec.CommandContext(ctx, r.executable, r.argv(request.WorkDir, path, args, environment, plan)...)
	cmd.Dir = "/"
	cmd.Env = sandboxLauncherEnvironment()

	cmd.ExtraFiles = mountFiles
	if err := restrictLauncherCapabilities(cmd, r.policy.policy); err != nil {
		procexec.CloseExtraFiles(cmd)

		return nil, err
	}

	return cmd, nil
}

func (r *bubblewrapRunner) commandPath(request procexec.Request) (string, error) {
	if err := r.policy.validateWorkDir(request.WorkDir); err != nil {
		return "", err
	}

	if request.Image != nil {
		return imagePath, nil
	}

	return r.policy.resolveExecutable(request.Path, request.WorkDir)
}

func (r *bubblewrapRunner) prepareMounts(image *os.File) (mountPlan, []*os.File, error) {
	plan, err := r.currentMountPlan()
	if err != nil {
		return mountPlan{}, nil, err
	}

	if r.policy.emptyFile != "" {
		for i, op := range plan.ops {
			if op.kind == opEmptyFile {
				plan.ops[i].kind = opBindRO
				plan.ops[i].source = r.policy.emptyFile
			}
		}
	}

	plan, files, err := pinMountPlan(plan)
	if err != nil {
		return mountPlan{}, nil, err
	}

	if image != nil {
		// The fresh /dev must precede the image; otherwise it would hide the executable.
		plan.ops = append(plan.ops, imageMount(image, 3+len(files)))
		files = append(files, image)
	}

	return plan, files, nil
}

func imageMount(image *os.File, fd int) mountOp {
	op := mountOp{kind: opImage, target: imagePath, fd: fd}

	path, err := os.Readlink(procexec.DescriptorPath(int(image.Fd())))
	if err != nil {
		return op
	}

	reachable, err := os.Stat(path)
	if err != nil {
		return op
	}

	pinned, err := image.Stat()
	if err == nil && os.SameFile(pinned, reachable) {
		op.kind = opBindRO
	}

	return op
}
