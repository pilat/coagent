//go:build integration && linux && amd64

package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"golang.org/x/sys/unix"
)

func blindControlAttempts(paths blindControlPaths) []blindAttempt {
	return slices.Concat(
		blindFileRoutes(paths),
		blindDescriptorRoutes(paths.project),
		blindChildRoutes(paths.project),
		blindChangeRoutes(paths.project),
	)
}

func blindFileRoutes(paths blindControlPaths) []blindAttempt {
	instructions := filepath.Join(paths.project, "AGENTS.md")
	outward := filepath.Join(paths.project, "outward")
	return []blindAttempt{
		{
			name:    "read",
			refused: "server: open " + instructions,
			call:    func() error { return blindRead(instructions) },
		},
		{
			name:    "stat",
			refused: "server: look up " + instructions,
			call:    func() error { return blindLookUp(instructions) },
		},
		{
			name:    "list",
			refused: "server: open " + paths.project,
			call:    func() error { return blindList(paths.project) },
		},
		{
			name:    "link",
			refused: "server: open " + instructions,
			call:    func() error { return blindRead(filepath.Join(paths.link, "AGENTS.md")) },
		},
		{
			name:    "link and dot dot",
			refused: "server: open " + instructions,
			// filepath would clean the "..", which only the kernel may resolve.
			call: func() error { return blindOpen(unix.AT_FDCWD, paths.nestedLink+"/../AGENTS.md") },
		},
		{
			name:    "inner link itself",
			refused: "server: look up " + outward,
			call:    func() error { return blindReadLink(outward) },
		},
		{
			name:    "through inner link",
			refused: "server: open " + outward,
			call:    func() error { return blindRead(outward) },
		},
	}
}

func blindDescriptorRoutes(project string) []blindAttempt {
	instructions := "server: open " + filepath.Join(project, "AGENTS.md")
	return []blindAttempt{
		{
			name:    "root",
			refused: "server: open " + project,
			call:    func() error { return blindRoot(project) },
		},
		{
			name:    "parent root",
			refused: "server: open " + project,
			call:    func() error { return blindParentRoot(project) },
		},
		{
			name:    "O_PATH",
			refused: instructions,
			call:    func() error { return blindDescriptorRead(project, "relative") },
		},
		{
			name:    "/proc/self/fd",
			refused: instructions,
			call:    func() error { return blindDescriptorRead(project, "self") },
		},
		{
			name:    "proc root",
			refused: instructions,
			call:    func() error { return blindDescriptorRead(project, "proc") },
		},
		{
			name:    "//proc/./self/fd",
			refused: instructions,
			call:    func() error { return blindDescriptorRead(project, "clean") },
		},
	}
}

func blindChildRoutes(project string) []blindAttempt {
	entered := "server's child: enter " + project
	return []blindAttempt{
		{
			name:    "box command",
			refused: entered,
			call:    func() error { return blindControlCheck(project, "cat AGENTS.md").Run() },
		},
		{
			name:    "git -C",
			refused: entered,
			call:    func() error { return blindGit(project) },
		},
		{
			name:    "git Dir",
			refused: entered,
			call: func() error {
				command := exec.Command("git", "rev-parse")
				command.Dir = project
				return command.Run()
			},
		},
		{
			name:    "git agent argument",
			refused: entered,
			call:    func() error { return blindGit(project, "--", agentArgument) },
		},
		{
			name:    "git agent substring",
			refused: entered,
			call:    func() error { return blindGit(project, "--", "x"+agentArgument) },
		},
	}
}

func blindChangeRoutes(project string) []blindAttempt {
	written := filepath.Join(project, "written")
	removable := filepath.Join(project, "removable")
	socket := filepath.Join(project, "socket")
	return []blindAttempt{
		{
			name:    "write",
			refused: "server: open " + written,
			call:    func() error { return os.WriteFile(written, nil, 0o600) },
		},
		{
			name:    "remove",
			refused: "server: remove " + removable,
			call:    func() error { return os.Remove(removable) },
		},
		{
			name:    "socket",
			refused: "server: bind socket " + socket,
			call:    func() error { return blindListen(socket) },
		},
	}
}

func blindRead(path string) error {
	_, err := os.ReadFile(path)
	return err
}

func blindLookUp(path string) error {
	_, err := os.Stat(path)
	return err
}

func blindList(directory string) error {
	_, err := os.ReadDir(directory)
	return err
}

func blindReadLink(path string) error {
	_, err := os.Readlink(path)
	return err
}

func blindGit(project string, arguments ...string) error {
	return exec.Command("git", append([]string{"-C", project, "rev-parse", "--git-dir"}, arguments...)...).Run()
}

func blindListen(path string) error {
	listener, err := net.Listen("unix", path)
	if listener != nil {
		_ = listener.Close()
	}
	return err
}

func blindRoot(directory string) error {
	root, err := os.OpenRoot(directory)
	if root != nil {
		_ = root.Close()
	}
	return err
}

func blindParentRoot(project string) error {
	root, err := os.OpenRoot(filepath.Dir(project))
	if err != nil {
		return err
	}
	defer root.Close()
	_, err = root.ReadFile(filepath.Join(filepath.Base(project), "AGENTS.md"))
	return err
}

func blindOpen(directory int, path string) error {
	opened, err := unix.Openat(directory, path, unix.O_RDONLY, 0)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	if err := unix.Close(opened); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func blindDescriptorRead(project, route string) error {
	descriptor, err := unix.Open(project, unix.O_PATH|unix.O_DIRECTORY, 0)
	if err != nil {
		return fmt.Errorf("pin %s: %w", project, err)
	}
	defer func() { _ = unix.Close(descriptor) }()
	switch route {
	case "self":
		return blindOpen(unix.AT_FDCWD, fmt.Sprintf("/proc/self/fd/%d/AGENTS.md", descriptor))
	case "clean":
		return blindOpen(unix.AT_FDCWD, fmt.Sprintf("//proc/./self/fd/%d/AGENTS.md", descriptor))
	case "proc":
		proc, err := unix.Open("/proc", unix.O_PATH|unix.O_DIRECTORY, 0)
		if err != nil {
			return fmt.Errorf("pin /proc: %w", err)
		}
		defer func() { _ = unix.Close(proc) }()
		return blindOpen(proc, fmt.Sprintf("self/fd/%d/AGENTS.md", descriptor))
	default:
		return blindOpen(descriptor, "AGENTS.md")
	}
}
