package safefile

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// ErrOutsideProject refuses a path that leaves the project, by its name or through a link.
var ErrOutsideProject = errors.New("path leads outside the project")

// Project reads files by absolute path and follows links only as far as they stay in the project.
type Project struct {
	root *os.Root
	path string
}

// OpenProject holds workDir open until Close.
func OpenProject(workDir string) (*Project, error) {
	canonical, err := filepath.EvalSymlinks(workDir)
	if err != nil {
		return nil, fmt.Errorf("resolve project: %w", err)
	}

	root, err := os.OpenRoot(canonical)
	if err != nil {
		return nil, fmt.Errorf("open project: %w", err)
	}

	return &Project{root: root, path: canonical}, nil
}

// Open opens a regular file or a directory for reading.
func (p *Project) Open(name string) (*os.File, error) {
	relative, err := p.relative(name)
	if err != nil {
		return nil, err
	}

	info, err := p.root.Stat(relative)
	if err != nil {
		return nil, fmt.Errorf("stat project file: %w", err)
	}

	if !info.Mode().IsRegular() && !info.IsDir() {
		return nil, fmt.Errorf("not a regular file: %s", name)
	}

	file, err := p.root.OpenFile(relative, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("open project file: %w", err)
	}

	return file, nil
}

// Stat describes what name leads to.
func (p *Project) Stat(name string) (fs.FileInfo, error) {
	relative, err := p.relative(name)
	if err != nil {
		return nil, err
	}

	info, err := p.root.Stat(relative)
	if err != nil {
		return nil, fmt.Errorf("stat project file: %w", err)
	}

	return info, nil
}

// ReadFile returns the content of a regular file.
func (p *Project) ReadFile(name string) ([]byte, error) {
	file, err := p.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("read project file: %w", err)
	}

	return content, nil
}

// Close releases the project's folder.
func (p *Project) Close() error {
	if err := p.root.Close(); err != nil {
		return fmt.Errorf("close project: %w", err)
	}

	return nil
}

// relative resolves links first, because os.Root refuses an absolute link that stays inside.
func (p *Project) relative(name string) (string, error) {
	resolved, err := filepath.EvalSymlinks(name)
	if errors.Is(err, os.ErrNotExist) && endsInDanglingLink(name) {
		return "", fmt.Errorf("link has no target: %s", name)
	}

	if err != nil {
		return "", fmt.Errorf("resolve project file: %w", err)
	}

	relative, err := filepath.Rel(p.path, resolved)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %s", ErrOutsideProject, name)
	}

	return relative, nil
}

// endsInDanglingLink distinguishes a missing link target from an absent path.
func endsInDanglingLink(name string) bool {
	path := name

	_, err := os.Lstat(path)
	for err != nil && path != filepath.Dir(path) {
		path = filepath.Dir(path)
		_, err = os.Lstat(path)
	}

	_, err = os.Stat(path)

	return err != nil
}
