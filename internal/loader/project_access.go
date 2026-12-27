package loader

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"

	"github.com/pilat/coagent/internal/safefile"
	"github.com/pilat/coagent/internal/sessionwire"
)

var _ fs.StatFS = projectDir{}

type projectDir struct {
	access *safefile.Access
	root   string
}

// Open applies the same project policy used for instruction candidates.
func (d projectDir) Open(name string) (fs.File, error) {
	opened, err := d.access.Open(filepath.Join(d.root, filepath.FromSlash(name)))
	if err != nil {
		return nil, fmt.Errorf("open project source: %w", err)
	}

	return opened.File, nil
}

// Stat keeps symlink classification inside the project's authority.
func (d projectDir) Stat(name string) (fs.FileInfo, error) {
	info, _, err := d.access.Stat(filepath.Join(d.root, filepath.FromSlash(name)))
	if err != nil {
		return nil, fmt.Errorf("stat project source: %w", err)
	}

	return info, nil
}

func readProject(
	workDir string,
	directories []string,
	reader sessionwire.SourceReader,
) ([]sessionwire.SourceFile, error) {
	access, err := safefile.New(safefile.ProjectPolicy(workDir), workDir)
	if err != nil {
		return nil, fmt.Errorf("contain project sources: %w", err)
	}
	defer func() { _ = access.Close() }()

	project := projectDir{
		access: access,
		root:   workDir,
	}
	var files []sessionwire.SourceFile
	var failures []error

	for _, directory := range directories {
		relative, relErr := filepath.Rel(workDir, directory)
		if relErr != nil {
			failures = append(failures, fmt.Errorf("name project source directory: %w", relErr))

			continue
		}

		sources, readErr := reader(project, filepath.ToSlash(relative))
		if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
			failures = append(failures, readErr)
		}

		for index := range sources {
			sources[index].Path = filepath.Join(workDir, filepath.FromSlash(sources[index].Path))
		}

		files = append(files, sources...)
	}

	return files, errors.Join(failures...)
}

func readSourceFile(path string, access *safefile.Access) ([]byte, error) {
	opened, err := access.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open rooted project source: %w", err)
	}
	defer func() { _ = opened.File.Close() }()

	content, err := io.ReadAll(opened.File)
	if err != nil {
		return nil, fmt.Errorf("read rooted project source: %w", err)
	}

	return content, nil
}

func sourceName(declared string, source sessionwire.SourceFile) string {
	name := declared
	if name == "" {
		name = source.Name
	}

	if source.Plugin != "" {
		name = source.Plugin + ":" + name
	}

	return name
}
