package procexec

import (
	"fmt"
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

// DescriptorPath addresses an inherited image without an installation-path lookup.
func DescriptorPath(fd int) string {
	return "/proc/self/fd/" + strconv.Itoa(fd)
}

// CloseImageOnExec keeps the inherited image out of a mode's own children.
func CloseImageOnExec(fd int) {
	syscall.CloseOnExec(fd)
}
