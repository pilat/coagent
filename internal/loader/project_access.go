package loader

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/pilat/coagent/internal/safefile"
	"github.com/pilat/coagent/internal/sessionwire"
)

var _ fs.StatFS = projectDir{}

type projectDir struct {
	files *safefile.Project
	root  string
}

// Open follows no link out of the project, as for instruction candidates.
func (d projectDir) Open(name string) (fs.File, error) {
	file, err := d.files.Open(filepath.Join(d.root, filepath.FromSlash(name)))
	if err != nil {
		return nil, fmt.Errorf("open project source: %w", err)
	}

	return file, nil
}

// Stat classifies a link only when it stays in the project.
func (d projectDir) Stat(name string) (fs.FileInfo, error) {
	info, err := d.files.Stat(filepath.Join(d.root, filepath.FromSlash(name)))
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
	opened, err := safefile.OpenProject(workDir)
	if err != nil {
		return nil, fmt.Errorf("contain project sources: %w", err)
	}
	defer func() { _ = opened.Close() }()

	project := projectDir{
		files: opened,
		root:  workDir,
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
