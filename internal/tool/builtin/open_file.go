package builtin

import (
	"fmt"
	"os"
	"syscall"

	"github.com/pilat/coagent/internal/safefile"
)

func openRegularFile(filePath string, access *safefile.Access, toolName string) (*os.File, os.FileInfo, error) {
	file, err := openFile(filePath, access)
	if err != nil {
		return nil, nil, err
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()

		return nil, nil, fmt.Errorf("stat file: %w", err)
	}

	if !info.Mode().IsRegular() {
		_ = file.Close()

		return nil, nil, fmt.Errorf("%s requires a regular file", toolName)
	}

	return file, info, nil
}

// A writer-less FIFO must not hang the daemon.
func openFile(filePath string, access *safefile.Access) (*os.File, error) {
	flags := os.O_RDONLY | syscall.O_NONBLOCK

	if access == nil {
		file, err := os.OpenFile(filePath, flags, 0)
		if err != nil {
			return nil, fmt.Errorf("open file: %w", err)
		}

		return file, nil
	}

	opened, err := access.OpenFile(filePath, flags, 0)
	if err != nil {
		return nil, fmt.Errorf("authorize read path: %w", err)
	}

	return opened.File, nil
}
