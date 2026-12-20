package sessionfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/pilat/coagent/internal/coagenthome"
)

// AppendInput continues only the named upload, removing its private directory on failure.
func AppendInput(projectID int64, path string, offset int64, content []byte) error {
	dir, name, err := projectFileName(projectID, coagenthome.InputFilesDirName, path)
	if err != nil {
		return err
	}

	if len(strings.Split(name, string(filepath.Separator))) != 3 {
		return errors.New("file is outside an upload's private directory")
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open input directory: %w", err)
	}
	defer root.Close()

	if err := appendInput(root, name, offset, content); err != nil {
		_ = root.RemoveAll(filepath.Dir(name))

		return err
	}

	return nil
}

func appendInput(root *os.Root, name string, offset int64, content []byte) error {
	file, err := root.OpenFile(name, os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("open input file: %w", err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("stat input file: %w", err)
	}

	if !info.Mode().IsRegular() || info.Size() != offset {
		return errors.New("input file does not match the upload offset")
	}

	if _, err := file.WriteAt(content, offset); err != nil {
		return fmt.Errorf("write file: %w", err)
	}

	return nil
}
