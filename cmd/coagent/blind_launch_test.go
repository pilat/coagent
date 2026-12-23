//go:build integration && linux && amd64

package main

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

type blindProgram struct {
	path        *byte
	arguments   []*byte
	environment []*byte
}

// No path calls may follow installation until the listener reaches the supervising test.
func launchBlind(argv []string) error {
	runtime.LockOSThread()

	program, err := prepareBlindProgram(argv)
	if err != nil {
		return err
	}

	listener, err := installBlindFilter(blindFilter())
	if err != nil {
		return err
	}

	if err := unix.Sendmsg(3, []byte{1}, unix.UnixRights(listener), nil, 0); err != nil {
		return fmt.Errorf("hand the listener over: %w", err)
	}

	unix.CloseOnExec(listener)
	unix.CloseOnExec(3)

	return program.execute()
}

func prepareBlindProgram(argv []string) (blindProgram, error) {
	path, err := unix.BytePtrFromString(argv[0])
	if err != nil {
		return blindProgram{}, fmt.Errorf("server path: %w", err)
	}

	arguments, err := syscall.SlicePtrFromStrings(argv)
	if err != nil {
		return blindProgram{}, fmt.Errorf("server arguments: %w", err)
	}

	environment, err := syscall.SlicePtrFromStrings(os.Environ())
	if err != nil {
		return blindProgram{}, fmt.Errorf("server environment: %w", err)
	}

	return blindProgram{path: path, arguments: arguments, environment: environment}, nil
}

func blindFilter() []unix.SockFilter {
	filter := []unix.SockFilter{{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: 0}}
	for number := range pathCalls {
		filter = append(filter,
			unix.SockFilter{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, K: uint32(number), Jt: 0, Jf: 1},
			unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_USER_NOTIF},
		)
	}

	return append(filter, unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_ALLOW})
}

func installBlindFilter(filter []unix.SockFilter) (int, error) {
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return 0, fmt.Errorf("give up new privileges: %w", err)
	}

	program := unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}
	//nolint:gosec // seccomp takes the filter program by address, and unix has no wrapper that returns a listener.
	listener, _, errno := unix.RawSyscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER,
		unix.SECCOMP_FILTER_FLAG_NEW_LISTENER, uintptr(unsafe.Pointer(&program)))
	if errno != 0 {
		return 0, fmt.Errorf("install the filter: %w", errno)
	}

	return int(listener), nil
}

func (p blindProgram) execute() error {
	//nolint:gosec // The filter already waits for answers, so exec needs raw pointers prepared before it.
	_, _, errno := unix.RawSyscall(unix.SYS_EXECVE, uintptr(unsafe.Pointer(p.path)),
		uintptr(unsafe.Pointer(&p.arguments[0])), uintptr(unsafe.Pointer(&p.environment[0])))

	return fmt.Errorf("execute the server: %w", errno)
}
