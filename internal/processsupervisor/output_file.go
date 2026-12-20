package processsupervisor

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// OutputPart keeps bytes and their observed bounds together while a process keeps writing.
type OutputPart struct {
	Content []byte
	Start   int64
	Size    int64
}

// ReadOutput fixes a part's bounds to one observed size while a process keeps writing.
func ReadOutput(path string, offset, maxBytes int64) (OutputPart, error) {
	file, size, err := openOutputFile(path)
	if err != nil {
		return OutputPart{}, err
	}
	defer file.Close()

	if offset < 0 {
		offset = max(size+offset, 0)
	}

	if offset > size || maxBytes < 0 {
		return OutputPart{}, errors.New("invalid captured output range")
	}

	content := make([]byte, min(maxBytes, size-offset))

	n, err := file.ReadAt(content, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return OutputPart{}, fmt.Errorf("read captured output: %w", err)
	}

	return OutputPart{
		Content: content[:n],
		Start:   offset,
		Size:    size,
	}, nil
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
