package sessionfile

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/pilat/coagent/internal/coagenthome"
)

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
