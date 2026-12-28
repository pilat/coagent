package coagenthome

import (
	"fmt"
	"io/fs"
	"os"
)

// SkillFolder keeps a global skill bound to its checked directory.
type SkillFolder struct {
	directory *os.File
}

// OpenSkillFolder follows the operator's own link to a global skill, or to all of them, and no link beyond it:
// where the operator's link leads, a box may have placed the next one.
func OpenSkillFolder(name string) (*SkillFolder, error) {
	path, err := globalPath(skillsDirName, name)
	if err != nil {
		return nil, err
	}

	held, err := openWithoutLinks(path)
	if err != nil {
		return nil, err
	}

	info, err := held.Stat()
	if err != nil {
		_ = held.Close()
		return nil, fmt.Errorf("inspect skill folder %s: %w", path, err)
	}

	if !info.IsDir() {
		_ = held.Close()
		return nil, fmt.Errorf("skill folder %s is not a directory", path)
	}

	return &SkillFolder{directory: held}, nil
}

// FS opens every entry beneath the held directory without following links.
func (f *SkillFolder) FS() fs.FS { return f }

// Open checks and reopens the same descriptor, so a replacement cannot redirect a read.
func (f *SkillFolder) Open(name string) (fs.File, error) {
	return reopenChecked(openWithoutLinksAt(int(f.directory.Fd()), name))
}

// Close releases the directory descriptor.
func (f *SkillFolder) Close() error {
	if err := f.directory.Close(); err != nil {
		return fmt.Errorf("close global skill folder: %w", err)
	}

	return nil
}
