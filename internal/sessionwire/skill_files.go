package sessionwire

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"unicode"
)

const (
	maxSourceFileBytes = 2 << 20
	maxSkillBytes      = 8 << 20
	maxSkillsBytes     = 16 << 20
	maxSkillEntries    = 500
	// JSON can escape one name byte as six ASCII characters.
	jsonNameExpansion = 6
	// JSON adds keys and punctuation even for empty files.
	skillFileOverhead = 32
)

var errSourceTooLarge = fmt.Errorf("larger than %d MB", maxSourceFileBytes>>20)

// SkillFile is one file beside a skill's document; Path is relative to the skill's folder.
type SkillFile struct {
	Path    string `json:"path"`
	Content []byte `json:"content"`
}

// SkillFolder is an opened skill folder that no link inside it leads out of.
type SkillFolder interface {
	FS() fs.FS
	Close() error
}

type skillFolderReader struct {
	folder  fs.FS
	entries int
	size    int
	files   []SkillFile
	skipped []string
}

// ReadSkillFolders reads each folder skill again, whole, through its opened folder; one that cannot be opened is left out.
func ReadSkillFolders[F SkillFolder](skills []SourceFile, open func(dir string) (F, error)) ([]SourceFile, error) {
	kept := make([]SourceFile, 0, len(skills))
	var failures []error

	for _, skill := range skills {
		if skill.folder {
			if err := readSkillFolder(&skill, open); err != nil {
				failures = append(failures, fmt.Errorf("skill %s: %w", skill.Name, err))

				continue
			}
		}

		kept = append(kept, skill)

		bundle := Sources{Skills: kept}
		if dropped := LimitSources(&bundle); len(dropped) != 0 {
			failures = append(failures, fmt.Errorf("source limit left out %q", dropped))
		}

		kept = bundle.Skills
	}

	return kept, errors.Join(failures...)
}

func skillSize(skill SourceFile) int {
	size := sourceOverhead + jsonNameExpansion*(len(skill.Name)+len(skill.Plugin)+len(skill.Path)) + len(skill.Content)
	for _, file := range skill.Files {
		size += skillFileOverhead + jsonNameExpansion*len(file.Path) + len(file.Content)
	}

	for _, skipped := range skill.Skipped {
		size += jsonNameExpansion * len(skipped)
	}

	return size
}

func readSkillFolder[F SkillFolder](skill *SourceFile, open func(dir string) (F, error)) error {
	folder, err := open(path.Dir(skill.Path))
	if err != nil {
		return fmt.Errorf("open its folder: %w", err)
	}
	defer func() { _ = folder.Close() }()

	reader := skillFolderReader{folder: folder.FS()}

	skill.Content, err = readSourceFile(reader.folder, SkillFileName)
	if err != nil {
		return fmt.Errorf("read its document: %w", err)
	}

	reader.size = len(skill.Content)

	if err := fs.WalkDir(reader.folder, ".", reader.visit); err != nil {
		return fmt.Errorf("read its files: %w", err)
	}

	skill.Files = reader.files
	skill.Skipped = reader.skipped

	return nil
}

func (r *skillFolderReader) visit(name string, entry fs.DirEntry, err error) error {
	controlName := strings.ContainsFunc(name, unicode.IsControl)
	if controlName {
		name = fmt.Sprintf("%q", name)
	}

	if err != nil {
		if name == "." {
			return err
		}

		return r.skipEntry(name, "cannot be read", entry)
	}

	if name == "." {
		return nil
	}

	r.entries++
	if r.entries > maxSkillEntries {
		r.skip(name+" and what follows it", fmt.Sprintf("more than %d entries", maxSkillEntries))

		return fs.SkipAll
	}

	if controlName {
		return r.skipEntry(name, "a control character", entry)
	}

	if name == SkillFileName {
		return nil
	}

	return r.readEntry(name, entry)
}

func (r *skillFolderReader) readEntry(name string, entry fs.DirEntry) error {
	// Hidden files may hold an operator's private data: .git, .env.
	if strings.HasPrefix(entry.Name(), ".") {
		return r.skipEntry(name, "hidden", entry)
	}

	if entry.IsDir() {
		return nil
	}

	if !entry.Type().IsRegular() {
		r.skip(name, "a link or not a regular file")

		return nil
	}

	return r.add(name)
}

func (r *skillFolderReader) add(name string) error {
	content, err := readSourceFile(r.folder, name)
	if errors.Is(err, errSourceTooLarge) {
		r.skip(name, err.Error())

		return nil
	}

	if err != nil {
		return r.skipEntry(name, "cannot be read", nil)
	}

	if r.size+len(content) > maxSkillBytes {
		r.skip(name+" and what follows it", fmt.Sprintf("the skill holds more than %d MB", maxSkillBytes>>20))

		return fs.SkipAll
	}

	r.size += len(content)
	r.files = append(r.files, SkillFile{
		Path:    name,
		Content: content,
	})

	return nil
}

func (r *skillFolderReader) skipEntry(name, reason string, entry fs.DirEntry) error {
	r.skip(name, reason)

	if entry != nil && entry.IsDir() {
		return fs.SkipDir
	}

	return nil
}

func (r *skillFolderReader) skip(name, reason string) {
	r.skipped = append(r.skipped, name+" ("+reason+")")
}

// readSourceFile stops at the limit, so a file that grows while it is read cannot fill the memory.
func readSourceFile(dir fs.FS, name string) ([]byte, error) {
	file, err := dir.Open(name)
	if err != nil {
		return nil, fmt.Errorf("open source: %w", err)
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(io.LimitReader(file, maxSourceFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read source: %w", err)
	}

	if len(content) > maxSourceFileBytes {
		return nil, errSourceTooLarge
	}

	return content, nil
}
