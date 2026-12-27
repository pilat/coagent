package sessionfile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/llmwire"
)

// File carries a path and size so notes need no disk access.
type File struct {
	Path string
	Size int64
}

// Inspected carries everything the server needs to accept a file and render its note.
type Inspected struct {
	File
	Image    bool
	Uploaded bool
	Refusal  string
}

// Inspect hides policy-denied files as missing and rejects pipes before image sniffing.
func Inspect(projectID int64, path string, readable func(path string) bool) Inspected {
	file := Inspected{Path: path}
	if !filepath.IsAbs(path) {
		file.Refusal = fmt.Sprintf("input file %q is not absolute", path)

		return file
	}

	if strings.ContainsFunc(path, unicode.IsControl) {
		file.Refusal = fmt.Sprintf("input file %q contains a control character", path)

		return file
	}

	if !readable(path) {
		err := &os.PathError{
			Op:   "stat",
			Path: path,
			Err:  syscall.ENOENT,
		}

		file.Refusal = fmt.Sprintf("inspect input file %q: %s", path, err)

		return file
	}

	info, err := os.Stat(path)
	if err != nil {
		file.Refusal = fmt.Sprintf("inspect input file %q: %s", path, err)

		return file
	}

	if !info.Mode().IsRegular() {
		file.Refusal = fmt.Sprintf("input file %q is not a regular file", path)

		return file
	}

	file.Size = info.Size()
	file.Image = readableImage(file.File)
	file.Uploaded = Uploaded(projectID, path)

	return file
}

// NamesInput refuses outside names before any agent inspects their targets.
func NamesInput(projectID int64, path string) bool {
	_, _, err := projectFileName(projectID, coagenthome.InputFilesDirName, path)

	return err == nil
}

func readableImage(file File) bool {
	if file.Size > llmwire.MaxImageBytes {
		return false
	}

	f, err := os.Open(file.Path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()

	return llmwire.ReadImageMIME(f) != ""
}
