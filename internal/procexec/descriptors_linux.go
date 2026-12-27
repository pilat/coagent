//go:build linux

package procexec

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// CloseDescriptorsOnExec prevents inherited parent descriptors reaching children.
func CloseDescriptorsOnExec() error {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return fmt.Errorf("list inherited descriptors: %w", err)
	}

	for _, entry := range entries {
		fd, err := strconv.Atoi(entry.Name())
		if err != nil {
			return fmt.Errorf("parse inherited descriptor %q: %w", entry.Name(), err)
		}

		if fd <= 2 {
			continue
		}

		if err := markDescriptorCloseOnExec(fd); err != nil && !errors.Is(err, unix.EBADF) {
			return err
		}
	}

	return nil
}

func markDescriptorCloseOnExec(fd int) error {
	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
	if err != nil {
		return fmt.Errorf("read descriptor %d flags: %w", fd, err)
	}

	if _, err := unix.FcntlInt(uintptr(fd), unix.F_SETFD, flags|unix.FD_CLOEXEC); err != nil {
		return fmt.Errorf("mark descriptor %d close-on-exec: %w", fd, err)
	}

	return nil
}
