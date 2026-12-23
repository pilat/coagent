//go:build integration && linux && amd64

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	// The kernel follows this many links in one path.
	maxLinks = 40

	socketLengthArgument = 2
	socketFamilySize     = 2
)

type pathWalk struct {
	pid      uint32
	resolved string
	rest     []string
	passed   []string
}

// readPath returns every location the kernel passes on its way, the last being where the path ends.
func readPath(request notification, at pathArgument) ([]string, error) {
	name, err := readName(request, at)
	if err != nil {
		return nil, err
	}

	if filepath.IsAbs(name) {
		return walkPath(request.Pid, "/", name)
	}

	base := fmt.Sprintf("/proc/%d/cwd", request.Pid)
	if at.directory >= 0 && int32(request.Args[at.directory]) != unix.AT_FDCWD {
		base = fmt.Sprintf("/proc/%d/fd/%d", request.Pid, int32(request.Args[at.directory]))
	}

	directory, err := os.Readlink(base)
	if err != nil {
		return nil, fmt.Errorf("%q beneath an unreadable directory: %w", name, err)
	}

	return walkPath(request.Pid, directory, name)
}

func walkPath(pid uint32, start, name string) ([]string, error) {
	walk := &pathWalk{
		pid:      pid,
		resolved: start,
		rest:     strings.Split(name, "/"),
		passed:   []string{start},
	}

	for links := 0; len(walk.rest) > 0; {
		target, err := walk.step()
		if err != nil {
			return nil, fmt.Errorf("%q through an unreadable link: %w", name, err)
		}

		if target == "" {
			continue
		}

		links++
		if links > maxLinks {
			return nil, fmt.Errorf("%q through more than %d links", name, maxLinks)
		}

		walk.follow(target)
	}

	return append(walk.passed, walk.resolved), nil
}

// step takes the next component; at a link it stays in the link's directory and returns the target.
func (w *pathWalk) step() (string, error) {
	component := w.rest[0]
	w.rest = w.rest[1:]

	path := filepath.Join(w.resolved, component)
	w.passed = append(w.passed, path)

	if component == "" || component == "." || component == ".." {
		w.resolved = path
		return "", nil
	}

	target, err := readLink(w.pid, path)
	if endsLinks(err) {
		w.resolved = filepath.Join(path, filepath.Join(w.rest...))
		w.rest = nil

		return "", nil
	}

	if err == nil && target == "" {
		w.resolved = path
	}

	return target, err
}

func (w *pathWalk) follow(target string) {
	if filepath.IsAbs(target) {
		w.resolved = "/"
	}

	w.rest = append(strings.Split(target, "/"), w.rest...)
}

// endsLinks holds for a directory the test may not search too: the server is the same user and gets no further.
func endsLinks(err error) bool {
	return errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.EACCES)
}

// readLink returns the target of a link, and nothing for any other file.
func readLink(pid uint32, path string) (string, error) {
	// Read here, these two would name the test instead of the asking process.
	switch path {
	case "/proc/self":
		return strconv.FormatUint(uint64(pid), 10), nil
	case "/proc/thread-self":
		return fmt.Sprintf("%d/task/%d", pid, pid), nil
	}

	target, err := os.Readlink(path)
	if errors.Is(err, unix.EINVAL) {
		return "", nil
	}

	return target, err
}

func readName(request notification, at pathArgument) (string, error) {
	if at.socket {
		return readSocketName(request, request.Args[at.path])
	}

	if request.Args[at.path] == 0 {
		return "", nil
	}

	raw := readMemory(request.Pid, request.Args[at.path], unix.PathMax)
	if len(raw) == 0 {
		return "", errors.New("a path that cannot be read")
	}

	name, _, terminated := bytes.Cut(raw, []byte{0})
	if !terminated {
		return "", errors.New("a path without a readable terminator")
	}

	return string(name), nil
}

// readSocketName is bounded by the call's length argument, because a full sun_path has no NUL.
func readSocketName(request notification, address uint64) (string, error) {
	length := min(int(int32(request.Args[socketLengthArgument])), unix.SizeofSockaddrUnix)
	if length <= socketFamilySize {
		return "", errNoPath
	}

	raw := readMemory(request.Pid, address, length)
	if len(raw) < length {
		return "", errors.New("a socket address that cannot be read")
	}

	if binary.NativeEndian.Uint16(raw) != unix.AF_UNIX || raw[socketFamilySize] == 0 {
		return "", errNoPath
	}

	name, _, _ := bytes.Cut(raw[socketFamilySize:], []byte{0})

	return string(name), nil
}

func openFlags(request notification) uint64 {
	if request.Nr != unix.SYS_OPENAT2 {
		return request.Args[openFlagArgument[request.Nr]]
	}

	how := readMemory(request.Pid, request.Args[2], 8)
	if len(how) < 8 {
		return 0
	}

	return binary.NativeEndian.Uint64(how)
}

// readMemory returns less than size where the memory behind the argument is not mapped.
func readMemory(pid uint32, address uint64, size int) []byte {
	memory, err := os.Open(fmt.Sprintf("/proc/%d/mem", pid))
	if err != nil {
		return nil
	}

	defer func() { _ = memory.Close() }()

	content := make([]byte, size)
	n, _ := memory.ReadAt(content, int64(address))

	return content[:n]
}
