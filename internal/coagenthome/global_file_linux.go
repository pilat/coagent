package coagenthome

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// openWithoutLinks checks the path and takes hold of what it names in one step, without opening it for reading.
func openWithoutLinks(path string) (*os.File, error) {
	return openWithoutLinksAt(unix.AT_FDCWD, path)
}

func openWithoutLinksAt(directory int, path string) (*os.File, error) {
	resolve := uint64(unix.RESOLVE_NO_SYMLINKS)
	if directory != unix.AT_FDCWD {
		resolve |= unix.RESOLVE_BENEATH
	}

	fd, err := unix.Openat2(directory, path, &unix.OpenHow{
		Flags:   unix.O_PATH | unix.O_CLOEXEC,
		Resolve: resolve,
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
