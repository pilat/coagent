package coagenthome

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// maxGlobalFileBytes is the limit that sessionwire sets for every other source of a run.
const maxGlobalFileBytes = 2 << 20

var _ fs.FS = globalDir("")

// globalDir is a folder of the coagent home whose files the operator may have linked.
type globalDir string

// Open refuses every link behind the operator's own one, and whatever is neither a file nor a folder.
func (d globalDir) Open(name string) (fs.File, error) {
	return openGlobal(append([]string{string(d)}, strings.Split(name, "/")...)...)
}

// ReadOwnFile reads a file that is there itself or through one link of the operator's, at path.
func ReadOwnFile(path string) ([]byte, error) {
	target, err := OwnFileTarget(path)
	if err != nil {
		return nil, err
	}

	return readGlobalFile(openChecked(target))
}

// OwnFileTarget names where path leads through at most one link, at path itself.
func OwnFileTarget(path string) (string, error) {
	path, err := namedPath(path)
	if err != nil {
		return "", err
	}

	return followOwnLink(filepath.Dir(path), filepath.Base(path)), nil
}

// HomePaths returns the home as named with its parent resolved, then with all links resolved.
func HomePaths(home string) ([]string, error) {
	named, err := namedPath(home)
	if err != nil {
		return nil, err
	}

	resolved, err := filepath.EvalSymlinks(named)
	if err != nil {
		return nil, fmt.Errorf("resolve coagent home: %w", err)
	}

	return []string{named, resolved}, nil
}

func namedPath(path string) (string, error) {
	folder, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", fmt.Errorf("resolve the folder of %s: %w", path, err)
	}

	return filepath.Join(folder, filepath.Base(path)), nil
}

func openGlobal(names ...string) (*os.File, error) {
	path, err := globalPath(names...)
	if err != nil {
		return nil, err
	}

	return openChecked(path)
}

// globalPath follows a link of the coagent home, where no box can write, and leaves later ones to openWithoutLinks.
func globalPath(names ...string) (string, error) {
	home, err := Dir()
	if err != nil {
		return "", err
	}

	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return "", fmt.Errorf("resolve the coagent home: %w", err)
	}

	return followOwnLink(home, names...), nil
}

// followOwnLink walks names from folder and follows only the first link on the way.
func followOwnLink(folder string, names ...string) string {
	path := folder

	for index, name := range names {
		path = filepath.Join(path, name)

		target, err := os.Readlink(path)
		if err != nil {
			continue
		}

		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}

		return filepath.Join(append([]string{target}, names[index+1:]...)...)
	}

	return path
}

// openChecked looks at what it holds before it opens it for reading, so a pipe is never opened.
func openChecked(path string) (*os.File, error) {
	return reopenChecked(openWithoutLinks(path))
}

func reopenChecked(held *os.File, err error) (*os.File, error) {
	if err != nil {
		return nil, err
	}

	defer func() { _ = held.Close() }()

	path := held.Name()

	info, err := held.Stat()
	if err != nil {
		return nil, fmt.Errorf("inspect %s: %w", path, err)
	}

	if !info.Mode().IsRegular() && !info.IsDir() {
		return nil, fmt.Errorf("not a regular file: %s", path)
	}

	if info.Mode().IsRegular() && info.Size() > maxGlobalFileBytes {
		return nil, fmt.Errorf("larger than %d MB: %s", maxGlobalFileBytes>>20, path)
	}

	file, err := os.Open(heldPath(held))
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}

	return file, nil
}

// readGlobalFile takes the result of an open and closes the file.
func readGlobalFile(file *os.File, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}

	defer func() { _ = file.Close() }()

	// A file that grows meanwhile is cut.
	content, err := io.ReadAll(io.LimitReader(file, maxGlobalFileBytes))
	if err != nil {
		return nil, fmt.Errorf("read its content: %w", err)
	}

	return content, nil
}

// heldPath names the file that was checked, whatever its own path shows by now.
func heldPath(held *os.File) string {
	return fmt.Sprintf("/proc/self/fd/%d", held.Fd())
}
