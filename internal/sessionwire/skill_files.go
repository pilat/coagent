package sessionwire

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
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
		LimitSkillFiles(kept)
	}

	return kept, errors.Join(failures...)
}

// LimitSkillFiles keeps the bundle below the agent protocol's message limit; the highest precedence keeps its files.
func LimitSkillFiles(skills []SourceFile) {
	total := 0

	for index := range slices.Backward(skills) {
		size := skillSize(skills[index])

		if total+size > maxSkillsBytes && (len(skills[index].Files) != 0 || len(skills[index].Skipped) != 0) {
			skills[index].Files = nil
			skills[index].Skipped = []string{
				fmt.Sprintf("all of its other files (the skills together hold more than %d MB)", maxSkillsBytes>>20),
			}

			size = skillSize(skills[index])
		}

		total += size
	}
}

func skillSize(skill SourceFile) int {
	size := jsonNameExpansion*(len(skill.Name)+len(skill.Plugin)+len(skill.Path)) + len(skill.Content)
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
	if err != nil {
		return err
	}

	if name == "." {
		return nil
	}

	r.entries++
	if r.entries > maxSkillEntries {
		r.skip(name+" and what follows it", fmt.Sprintf("more than %d entries", maxSkillEntries))

		return fs.SkipAll
	}

	if name == SkillFileName {
		return nil
	}

	// Hidden files may hold an operator's private data: .git, .env.
	if strings.HasPrefix(entry.Name(), ".") {
		r.skip(name, "hidden")

		if entry.IsDir() {
			return fs.SkipDir
		}

		return nil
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
		return fmt.Errorf("read %s: %w", name, err)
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
