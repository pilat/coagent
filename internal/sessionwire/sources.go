package sessionwire

import (
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// SkillFileName names the document read from a skill directory.
const SkillFileName = "SKILL.md"

// Skill keeps an operator's listing independent of a skill's executable content.
type Skill struct {
	Name        string
	Description string
}

// Sources carries raw run inputs; Skills and Subagents run from lowest to highest precedence.
type Sources struct {
	Context      SourceFile   `json:"context"`
	Skills       []SourceFile `json:"skills"`
	Subagents    []SourceFile `json:"subagents"`
	HookSettings SourceFile   `json:"hook_settings"`
	MCPServers   []MCPServer  `json:"mcp_servers"`
}

// SourceFile preserves a file's bytes before parsing. An empty Path means the file is absent.
type SourceFile struct {
	Name    string `json:"name"`
	Plugin  string `json:"plugin"`
	Path    string `json:"path"`
	Content []byte `json:"content"`
	// Files and Skipped describe the rest of a global or marketplace skill's folder.
	Files   []SkillFile `json:"files,omitempty"`
	Skipped []string    `json:"skipped,omitempty"`
	folder  bool        `json:"-"`
}

// SourceReader leaves path authority and symlink handling to the supplied filesystem.
type SourceReader func(dir fs.FS, dirPath string) ([]SourceFile, error)

// ReadSkillFiles reads each directory's SKILL.md and each Markdown file in name order.
func ReadSkillFiles(dir fs.FS, dirPath string) ([]SourceFile, error) {
	return readSourceFiles(dir, dirPath, true)
}

// ReadSubagentFiles reads Markdown files in name order without descending into directories.
func ReadSubagentFiles(dir fs.FS, dirPath string) ([]SourceFile, error) {
	return readSourceFiles(dir, dirPath, false)
}

func readSourceFiles(dir fs.FS, dirPath string, skillFolders bool) ([]SourceFile, error) {
	entries, err := fs.ReadDir(dir, dirPath)
	if err != nil {
		return nil, fmt.Errorf("read source directory %s: %w", dirPath, err)
	}

	var files []SourceFile
	total := 0

	for _, entry := range entries {
		source := readSourceEntry(dir, dirPath, entry, skillFolders)
		if source == nil {
			continue
		}

		total += skillSize(*source)
		if total > maxSkillsBytes {
			return files, fmt.Errorf("sources exceed 16 MB; left out %q and what follows it", source.Path)
		}

		files = append(files, *source)
	}

	return files, nil
}

func readSourceEntry(dir fs.FS, dirPath string, entry fs.DirEntry, skillFolders bool) *SourceFile {
	name := entry.Name()
	relativePath := path.Join(dirPath, name)

	isDir := entry.IsDir()
	if skillFolders && entry.Type()&fs.ModeSymlink != 0 {
		info, statErr := fs.Stat(dir, relativePath)
		if statErr != nil {
			return nil
		}

		isDir = info.IsDir()
	}

	if isDir {
		if !skillFolders {
			return nil
		}

		relativePath = path.Join(relativePath, SkillFileName)
	} else {
		if !strings.HasSuffix(name, ".md") {
			return nil
		}

		name = strings.TrimSuffix(name, ".md")
	}

	// Opening a pipe would wait for its writer.
	if info, statErr := fs.Stat(dir, relativePath); statErr != nil || !info.Mode().IsRegular() {
		return nil
	}

	content, readErr := readSourceFile(dir, relativePath)
	if readErr != nil {
		return nil
	}

	return &SourceFile{
		Name:    name,
		Path:    relativePath,
		Content: content,
		folder:  isDir,
	}
}
