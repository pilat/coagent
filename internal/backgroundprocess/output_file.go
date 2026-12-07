package backgroundprocess

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// ReadTail returns at most maxBytes captured bytes and the number omitted from the start.
func ReadTail(path string, maxBytes int64) ([]byte, int64, error) {
	file, size, err := openOutputFile(path)
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()

	return readTail(file, size, maxBytes)
}

func readTail(file *os.File, size, maxBytes int64) ([]byte, int64, error) {
	omitted := max(size-max(maxBytes, 0), 0)
	output := make([]byte, size-omitted)

	n, err := file.ReadAt(output, omitted)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, 0, fmt.Errorf("read captured output: %w", err)
	}

	return output[:n], omitted, nil
}

func openOutputFile(path string) (*os.File, int64, error) {
	// Opening a FIFO can block, so reject non-regular files before opening.
	info, err := os.Stat(path)
	if err != nil {
		return nil, 0, fmt.Errorf("stat captured output: %w", err)
	}

	if !info.Mode().IsRegular() {
		return nil, 0, errors.New("captured output is not a regular file")
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, 0, fmt.Errorf("open captured output: %w", err)
	}

	info, err = file.Stat()
	if err != nil {
		_ = file.Close()

		return nil, 0, fmt.Errorf("stat opened output: %w", err)
	}

	if !info.Mode().IsRegular() {
		_ = file.Close()

		return nil, 0, errors.New("captured output is not a regular file")
	}

	return file, info.Size(), nil
}
