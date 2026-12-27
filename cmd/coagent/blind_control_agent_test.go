//go:build integration && linux && amd64

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

func blindControlAgent() error {
	project := os.Getenv("BLINDFOLD_CONTROL_PROJECT")
	label := os.Getenv("BLINDFOLD_CONTROL_LABEL")
	content, err := os.ReadFile(filepath.Join(project, "AGENTS.md"))
	if err != nil {
		return fmt.Errorf("agent read: %w", err)
	}
	if string(content) != "project instructions" {
		return fmt.Errorf("agent read: %q", content)
	}
	if err := os.WriteFile(filepath.Join(project, label), []byte("agent write"), 0o600); err != nil {
		return fmt.Errorf("agent write: %w", err)
	}
	git := exec.Command("git", "status", "--short")
	git.Dir = project
	output, err := git.CombinedOutput()
	if err != nil {
		return fmt.Errorf("agent git: %q, %w", output, err)
	}
	if !bytes.Contains(output, []byte(label)) {
		return fmt.Errorf("agent git: %q", output)
	}
	box := exec.Command("bwrap", "--die-with-parent", "--unshare-user", "--unshare-pid",
		"--ro-bind", "/", "/", "--proc", "/proc", "--dev", "/dev", "--",
		"bash", "-c", "cat AGENTS.md")
	box.Dir = project
	output, err = box.CombinedOutput()
	if err != nil {
		return fmt.Errorf("agent nested box: %q, %w", output, err)
	}
	if string(output) != "project instructions" {
		return fmt.Errorf("agent nested box: %q", output)
	}
	fmt.Printf("agent %s: read, write, git, nested box succeeded\n", label)
	return nil
}

func blindControlStartAgent(project string, boxed bool) error {
	image, err := os.Open("/proc/self/exe")
	if err != nil {
		return fmt.Errorf("open own image: %w", err)
	}
	defer image.Close()
	command := exec.Command("/proc/self/fd/3")
	command.Args = []string{"coagent", agentArgument}
	command.ExtraFiles = []*os.File{image}
	label := "plain-agent"
	if boxed {
		command, err = blindControlBox(project, image)
		if err != nil {
			return fmt.Errorf("make the agent's box: %w", err)
		}
		defer command.ExtraFiles[0].Close()
		defer command.ExtraFiles[1].Close()
		label = "boxed-agent"
	}
	command.Dir = "/"
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Pdeathsig: syscall.SIGKILL}
	command.Env = isolatedProcessEnv(os.Environ(), os.Getenv("HOME"))
	command.Env = append(command.Env, "BLINDFOLD_CONTROL_PROJECT="+project, "BLINDFOLD_CONTROL_LABEL="+label)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	return command.Run()
}

func blindControlBox(project string, image *os.File) (*exec.Cmd, error) {
	pin, err := unix.Openat2(unix.AT_FDCWD, project,
		&unix.OpenHow{Flags: unix.O_PATH | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS})
	if err != nil {
		return nil, fmt.Errorf("pin the project: %w", err)
	}
	projectFile := os.NewFile(uintptr(pin), "project")
	root, err := unix.Open("/", unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		_ = projectFile.Close()
		return nil, fmt.Errorf("pin the root: %w", err)
	}
	command := exec.Command("bwrap", "--die-with-parent", "--unshare-user", "--unshare-pid", "--unshare-ipc",
		"--cap-drop", "ALL", "--ro-bind-fd", "3", "/", "--bind-fd", "4", project,
		"--proc", "/proc", "--dev", "/dev", "--ro-bind-fd", "5", "/dev/coagent",
		"--chdir", "/", "--", "/dev/coagent", agentArgument)
	command.ExtraFiles = []*os.File{os.NewFile(uintptr(root), "root"), projectFile, image}
	return command, nil
}
