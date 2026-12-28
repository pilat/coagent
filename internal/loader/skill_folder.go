package loader

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/sessionwire"
)

const skillDigestBytes = 8

// SkillFolder is the box's copy of a global or marketplace skill's folder. Dir names the content,
// so a changed skill gets a folder of its own.
type SkillFolder struct {
	Dir     string
	Skipped []string
	files   []sessionwire.SkillFile
	err     error
}

// WriteSkillFile replaces a stored copy in one rename and leaves it executable, without a write bit.
func WriteSkillFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create skill directory: %w", err)
	}

	file, err := os.CreateTemp(filepath.Dir(path), ".fetch-*")
	if err != nil {
		return fmt.Errorf("create skill file: %w", err)
	}

	if err := replaceSkillFile(file, path, data); err != nil {
		_ = os.Remove(file.Name())

		return err
	}

	return nil
}

func newSkillFolder(projectID int64, name string, source sessionwire.SourceFile) *SkillFolder {
	if len(source.Files) == 0 && len(source.Skipped) == 0 {
		return nil
	}

	folder := &SkillFolder{
		Skipped: source.Skipped,
		files: append(slices.Clone(source.Files), sessionwire.SkillFile{
			Path:    sessionwire.SkillFileName,
			Content: source.Content,
		}),
	}

	project, err := coagenthome.ProcessProjectDir(projectID)
	if err != nil {
		folder.err = fmt.Errorf("locate skill files: %w", err)

		return folder
	}

	folder.Dir = filepath.Join(project, coagenthome.SkillFilesDirName, skillFolderName(name, folder.files))

	return folder
}

func skillFolderName(name string, files []sessionwire.SkillFile) string {
	digest := sha256.New()
	for _, file := range files {
		_, _ = fmt.Fprintf(digest, "%q %d\n", file.Path, len(file.Content))
		_, _ = digest.Write(file.Content)
	}

	label := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}

		return '_'
	}, name)

	return label + "-" + hex.EncodeToString(digest.Sum(nil)[:skillDigestBytes])
}

// store writes every file at each activation, because commands in the box can change the copies.
func (f *SkillFolder) store() error {
	if f == nil {
		return nil
	}

	if f.err != nil {
		return f.err
	}

	for _, file := range f.files {
		if err := WriteSkillFile(filepath.Join(f.Dir, filepath.FromSlash(file.Path)), file.Content); err != nil {
			return fmt.Errorf("%s: %w", file.Path, err)
		}
	}

	return nil
}

func replaceSkillFile(file *os.File, path string, data []byte) error {
	defer func() { _ = file.Close() }()

	if _, err := file.Write(data); err != nil {
		return fmt.Errorf("write skill file: %w", err)
	}

	if err := file.Chmod(0o500); err != nil {
		return fmt.Errorf("set skill file mode: %w", err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("close skill file: %w", err)
	}

	if err := os.Rename(file.Name(), path); err != nil {
		return fmt.Errorf("replace skill file: %w", err)
	}

	return nil
}
