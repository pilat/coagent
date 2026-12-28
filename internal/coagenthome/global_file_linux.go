package coagenthome

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// openWithoutLinks checks the path and takes hold of what it names in one step, without opening it for reading.
func openWithoutLinks(path string) (*os.File, error) {
	fd, err := unix.Openat2(unix.AT_FDCWD, path, &unix.OpenHow{
		Flags:   unix.O_PATH | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
	if errors.Is(err, unix.ELOOP) {
		return nil, fmt.Errorf("%s leads through a link that is not followed: %w", path, err)
	}

	if err != nil {
		return nil, &os.PathError{
			Op:   "open",
			Path: path,
			Err:  err,
		}
	}

	return os.NewFile(uintptr(fd), path), nil
}
