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

const (
	maxNameBytes      = 200
	maxExtensionBytes = 20
)

// SaveInput preserves a client's name beneath a private, collision-free directory.
func SaveInput(projectID, sessionID int64, name string, content []byte) (File, error) {
	return save(projectID, sessionID, coagenthome.InputFilesDirName, name, content)
}

// SaveSent preserves the checked bytes beneath the project's private sent-files directory.
func SaveSent(projectID, sessionID int64, name string, content []byte) (File, error) {
	return save(projectID, sessionID, coagenthome.SentFilesDirName, name, content)
}

// Uploaded accepts regular files inside the project's input-files directory.
// Outside paths and links out are refused without inspecting their targets.
func Uploaded(projectID int64, path string) bool {
	dir, name, err := projectFileName(projectID, coagenthome.InputFilesDirName, path)
	if err != nil {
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

func save(projectID, sessionID int64, directory, name string, content []byte) (File, error) {
	project, err := coagenthome.ProcessProjectDir(projectID)
	if err != nil {
		return File{}, fmt.Errorf("locate %s directory: %w", directory, err)
	}

	parent := filepath.Join(project, directory, strconv.FormatInt(sessionID, 10))
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return File{}, fmt.Errorf("create %s directory: %w", directory, err)
	}

	dir, err := os.MkdirTemp(parent, "")
	if err != nil {
		return File{}, fmt.Errorf("create %s directory: %w", directory, err)
	}

	path := filepath.Join(dir, safeName(name))
	if err := os.WriteFile(path, content, 0o600); err != nil {
		_ = os.RemoveAll(dir)

		return File{}, fmt.Errorf("write %s file: %w", directory, err)
	}

	return File{Path: path, Size: int64(len(content))}, nil
}

func safeName(name string) string {
	name = filepath.Base(name)
	if name == string(filepath.Separator) {
		return "file"
	}

	name = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) ||
			r == '.' || r == '_' || r == '-' || r == ' ' {
			return r
		}

		return '_'
	}, name)

	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "file"
	}

	if len(name) <= maxNameBytes {
		return name
	}

	ext := truncateName(filepath.Ext(name), maxExtensionBytes)
	stem := strings.TrimSuffix(name, filepath.Ext(name))

	return truncateName(stem, maxNameBytes-len(ext)) + ext
}

func truncateName(name string, limit int) string {
	if len(name) <= limit {
		return name
	}

	return strings.ToValidUTF8(name[:limit], "")
}
