//go:build integration && linux && amd64

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func startBlind(cmd *exec.Cmd, argv []string, projects, names []string) (*blindfold, error) {
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("make the launcher's socket: %w", err)
	}
	defer func() { _ = unix.Close(pair[0]) }()
	sent := os.NewFile(uintptr(pair[1]), "listener")
	defer sent.Close()
	if err := unix.SetsockoptTimeval(pair[0], unix.SOL_SOCKET, unix.SO_RCVTIMEO, &unix.Timeval{Sec: 30}); err != nil {
		return nil, fmt.Errorf("bound the listener handoff: %w", err)
	}
	cmd.Args = append([]string{cmd.Path, "__blind_launch"}, argv...)
	cmd.ExtraFiles = []*os.File{sent}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start the launcher: %w", err)
	}
	_ = sent.Close()
	listener, err := receiveBlindListener(pair[0])
	if err != nil {
		cleanupErr := reapBlindLauncher(cmd)
		if output, ok := cmd.Stderr.(interface{ String() string }); ok {
			err = fmt.Errorf("%w: %s", err, output.String())
		}
		return nil, errors.Join(err, cleanupErr)
	}
	b := &blindfold{
		listener:      listener,
		server:        cmd.Process.Pid,
		projects:      projects,
		names:         names,
		known:         make(map[processIdentity]side),
		agentProjects: make(map[string]int),
		done:          make(chan struct{}),
		stop:          make(chan struct{}),
	}
	go b.run()
	return b, nil
}

func reapBlindLauncher(command *exec.Cmd) error {
	done := make(chan struct{})
	go func() {
		_ = command.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	default:
	}
	if err := cancelBlindCommand(command); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("kill the failed launcher: %w", err)
	}
	select {
	case <-done:
		return nil
	case <-time.After(5 * time.Second):
		return fmt.Errorf("failed launcher was not reaped")
	}
}

func cancelBlindCommand(command *exec.Cmd) error {
	pid := command.Process.Pid
	cwd, cwdErr := os.Readlink(fmt.Sprintf("/proc/%d/cwd", pid))
	line, argvErr := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if os.IsNotExist(cwdErr) || os.IsNotExist(argvErr) {
		return os.ErrProcessDone
	}
	if cwdErr != nil || argvErr != nil {
		return errors.Join(cwdErr, argvErr)
	}
	argv := strings.Split(strings.TrimSuffix(string(line), "\x00"), "\x00")
	directory := command.Dir
	if directory == "" {
		directory = "."
	}
	directory, err := filepath.Abs(directory)
	if err != nil {
		return fmt.Errorf("resolve directory %q: %w", command.Dir, err)
	}
	launched := len(argv) >= 2 && argv[0] == command.Path && argv[1] == "__blind_server"
	if cwd != directory || (!slices.Equal(argv, command.Args) && !launched) {
		return fmt.Errorf("process ownership changed: cwd=%q argv=%q", cwd, argv)
	}
	return command.Process.Kill()
}

func receiveBlindListener(socket int) (int, error) {
	rights := make([]byte, unix.CmsgSpace(4))
	size, err := receiveBlindRights(socket, rights)
	if err != nil {
		return 0, fmt.Errorf("the kernel refused the filter; launcher output has the reason: %w", err)
	}
	if size == 0 {
		return 0, fmt.Errorf("the kernel refused the filter; launcher closed the listener handoff")
	}
	messages, err := unix.ParseSocketControlMessage(rights[:size])
	if err != nil {
		return 0, fmt.Errorf("parse listener control message: %w", err)
	}
	if len(messages) != 1 {
		return 0, fmt.Errorf("received %d listener control messages, want one", len(messages))
	}
	listeners, err := unix.ParseUnixRights(&messages[0])
	if err != nil {
		return 0, fmt.Errorf("parse listener descriptors: %w", err)
	}
	if len(listeners) != 1 {
		return 0, fmt.Errorf("received %d listener descriptors, want one", len(listeners))
	}
	unix.CloseOnExec(listeners[0])
	return listeners[0], nil
}

func receiveBlindRights(socket int, rights []byte) (int, error) {
	for {
		_, size, _, _, err := unix.Recvmsg(socket, make([]byte, 1), rights, 0)
		if !errors.Is(err, unix.EINTR) {
			return size, err
		}
	}
}

func (b *blindfold) close() error {
	close(b.stop)
	select {
	case <-b.done:
		return unix.Close(b.listener)
	case <-time.After(5 * time.Second):
		return fmt.Errorf("blindfold did not stop")
	}
}
