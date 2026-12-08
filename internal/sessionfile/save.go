package sessionfile

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/pilat/coagent/internal/coagenthome"
)

// SaveInput preserves a client's name beneath a private, collision-free directory.
func SaveInput(projectID, sessionID int64, name string, content []byte) (File, error) {
	project, err := coagenthome.ProcessProjectDir(projectID)
	if err != nil {
		return File{}, fmt.Errorf("locate input directory: %w", err)
	}

	parent := filepath.Join(project, coagenthome.InputFilesDirName, strconv.FormatInt(sessionID, 10))
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return File{}, fmt.Errorf("create input directory: %w", err)
	}

	dir, err := os.MkdirTemp(parent, "")
	if err != nil {
		return File{}, fmt.Errorf("create input directory: %w", err)
	}

	path := filepath.Join(dir, safeName(name))
	if err := os.WriteFile(path, content, 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return File{}, fmt.Errorf("write input file: %w", err)
	}

	return File{Path: path, Size: int64(len(content))}, nil
}

// Uploaded accepts regular files inside the project's input-files directory.
// Outside paths and links out are refused without inspecting their targets.
func Uploaded(projectID int64, path string) bool {
	project, err := coagenthome.ProcessProjectDir(projectID)
	if err != nil || path != filepath.Clean(path) {
		return false
	}

	dir := filepath.Join(project, coagenthome.InputFilesDirName)

	name, inside := strings.CutPrefix(path, dir+string(filepath.Separator))
	if !inside {
		return false
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }()

	info, err := root.Stat(name)

	return err == nil && info.Mode().IsRegular()
}

func safeName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}

		return r
	}, strings.ToValidUTF8(filepath.Base(name), ""))

	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || name == string(filepath.Separator) {
		return "file"
	}

	if len(name) <= 200 {
		return name
	}

	ext := truncateName(filepath.Ext(name), 20)
	stem := strings.TrimSuffix(name, filepath.Ext(name))

	return truncateName(stem, 200-len(ext)) + ext
}

func truncateName(name string, limit int) string {
	if len(name) <= limit {
		return name
	}

	return strings.ToValidUTF8(name[:limit], "")
}
