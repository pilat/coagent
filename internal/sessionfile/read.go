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

// ReadSent reads at most limit bytes of a regular file kept for this project.
func ReadSent(projectID int64, sent File, offset int64, limit int) ([]byte, int64, error) {
	file, err := openSent(projectID, sent)
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()

	if offset > sent.Size {
		return nil, 0, fmt.Errorf("offset exceeds sent file size %d", sent.Size)
	}

	content := make([]byte, min(int64(limit), sent.Size-offset))
	if _, err := file.ReadAt(content, offset); err != nil {
		return nil, 0, fmt.Errorf("read sent file: %w", err)
	}

	return content, sent.Size - offset - int64(len(content)), nil
}

func openSent(projectID int64, sent File) (*os.File, error) {
	dir, name, err := projectFileName(projectID, coagenthome.SentFilesDirName, sent.Path)
	if err != nil {
		return nil, err
	}

	project := filepath.Dir(dir)

	processes, err := filepath.EvalSymlinks(filepath.Dir(project))
	if err != nil {
		return nil, fmt.Errorf("resolve sent processes directory: %w", err)
	}

	resolved, err := filepath.EvalSymlinks(sent.Path)
	if err != nil {
		return nil, fmt.Errorf("resolve sent file: %w", err)
	}

	// The daemon writes no links here, so a redirected path is not the row's copy.
	if resolved != filepath.Join(processes, filepath.Base(project), coagenthome.SentFilesDirName, name) {
		return nil, ErrChanged
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open sent directory: %w", err)
	}
	defer root.Close()

	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("open sent file: %w", err)
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()

		return nil, fmt.Errorf("stat sent file: %w", err)
	}

	if !info.Mode().IsRegular() || info.Size() != sent.Size {
		_ = file.Close()

		return nil, ErrChanged
	}

	return file, nil
}

func projectFileName(projectID int64, directory, path string) (string, string, error) {
	project, err := coagenthome.ProcessProjectDir(projectID)
	if err != nil {
		return "", "", fmt.Errorf("locate project files: %w", err)
	}

	dir := filepath.Join(project, directory)

	name, inside := strings.CutPrefix(path, dir+string(filepath.Separator))
	if !inside || path != filepath.Clean(path) {
		return "", "", errors.New("file is outside the project's directory")
	}

	return dir, name, nil
}
