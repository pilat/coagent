package safefile

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

// OpenRegular opens path for reading and refuses anything but a regular file.
func OpenRegular(path string) (*os.File, os.FileInfo, error) {
	// Opening a pipe, even without blocking, releases a writer that waits for its real reader.
	if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("not a regular file: %s", path)
	}

	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("open file: %w", err)
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()

		return nil, nil, fmt.Errorf("stat file: %w", err)
	}

	if !info.Mode().IsRegular() {
		_ = file.Close()

		return nil, nil, fmt.Errorf("not a regular file: %s", path)
	}

	return file, info, nil
}

// ReadRegular returns the content of a regular file.
func ReadRegular(path string) ([]byte, error) {
	file, _, err := OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	return content, nil
}
