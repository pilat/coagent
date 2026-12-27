package procexec

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"syscall"
)

// OpenImage pins the running build even when its installation path is replaced.
func OpenImage() (*os.File, error) {
	image, err := os.Open("/proc/self/exe")
	if err != nil {
		return nil, fmt.Errorf("open running image: %w", err)
	}

	return image, nil
}

// CopyImage replaces path with a copy of the running build in one rename.
func CopyImage(path string) error {
	image, err := OpenImage()
	if err != nil {
		return err
	}
	defer image.Close()

	info, err := image.Stat()
	if err != nil {
		return fmt.Errorf("inspect running image: %w", err)
	}

	staged := path + ".new"

	file, err := os.OpenFile(staged, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return fmt.Errorf("create image copy: %w", err)
	}

	_, copyErr := io.Copy(file, image)
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return fmt.Errorf("copy running image: %w", err)
	}

	if err := os.Rename(staged, path); err != nil {
		return fmt.Errorf("publish image copy: %w", err)
	}

	return nil
}

// DescriptorPath addresses an inherited image without an installation-path lookup.
func DescriptorPath(fd int) string {
	return "/proc/self/fd/" + strconv.Itoa(fd)
}

// CloseImageOnExec keeps the inherited image out of a mode's own children.
func CloseImageOnExec(fd int) {
	syscall.CloseOnExec(fd)
}
