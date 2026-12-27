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

	for _, entry := range entries {
		name := entry.Name()
		relativePath := path.Join(dirPath, name)

		isDir := entry.IsDir()
		if skillFolders && entry.Type()&fs.ModeSymlink != 0 {
			if info, statErr := fs.Stat(dir, relativePath); statErr == nil {
				isDir = info.IsDir()
			}
		}

		if isDir {
			if !skillFolders {
				continue
			}

			relativePath = path.Join(relativePath, SkillFileName)
		} else {
			if !strings.HasSuffix(name, ".md") {
				continue
			}

			name = strings.TrimSuffix(name, ".md")
		}

		content, readErr := fs.ReadFile(dir, relativePath)
		if readErr != nil {
			continue
		}

		files = append(files, SourceFile{
			Name:    name,
			Path:    relativePath,
			Content: content,
		})
	}

	return files, nil
}
