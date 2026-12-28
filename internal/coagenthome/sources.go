package coagenthome

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

const (
	globalContextFileName  = "AGENTS.md"
	skillsDirName          = "skills"
	globalSubagentsDirName = "agents"
)

var globalContextNames = [][]string{
	{DirName, globalContextFileName},
	{".claude", "CLAUDE.md"},
	{".codex", globalContextFileName},
	{".config", "opencode", globalContextFileName},
	{".gemini", "GEMINI.md"},
}

// ReadGlobalContext preserves the winning candidate's path and bytes, even after an earlier read error.
func ReadGlobalContext() (string, []byte, error) {
	home, err := UserHome()
	if err != nil {
		return "", nil, fmt.Errorf("resolve global context home: %w", err)
	}

	var failures []error

	for _, names := range globalContextNames {
		parts := append([]string{home}, names...)
		candidate := filepath.Join(parts...)

		content, readErr := readGlobalContext(home, names)
		if readErr != nil {
			if !errors.Is(readErr, os.ErrNotExist) {
				failures = append(failures, fmt.Errorf("read global context %s: %w", candidate, readErr))
			}

			continue
		}

		if len(bytes.TrimSpace(content)) > 0 {
			return candidate, content, errors.Join(failures...)
		}
	}

	return "", nil, errors.Join(failures...)
}

// ReadSettings reads only coagent's global hook settings; interactive settings have no authority here.
func ReadSettings() (string, []byte, error) {
	settings, err := Join(SettingsFileName)
	if err != nil {
		return "", nil, fmt.Errorf("resolve global hook settings: %w", err)
	}

	content, err := readGlobalFile(openGlobal(SettingsFileName))
	if err != nil {
		return settings, nil, fmt.Errorf("read global hook settings %s: %w", settings, err)
	}

	return settings, content, nil
}

// GlobalSkills follows the operator's own link to the skills or to one of them, and no link beyond it.
func GlobalSkills() (fs.FS, string, error) {
	return globalSources(skillsDirName)
}

// GlobalSubagents follows the operator's own links as GlobalSkills does.
func GlobalSubagents() (fs.FS, string, error) {
	return globalSources(globalSubagentsDirName)
}

func globalSources(name string) (fs.FS, string, error) {
	directory, err := Join(name)
	if err != nil {
		return nil, "", fmt.Errorf("resolve global %s: %w", name, err)
	}

	return globalDir(name), directory, nil
}

func readGlobalContext(home string, names []string) ([]byte, error) {
	if names[0] == DirName {
		return readGlobalFile(openGlobal(names[1:]...))
	}

	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		return nil, fmt.Errorf("resolve the user's home: %w", err)
	}

	// Such a folder may be a project, so a link inside it can be a box's; only the link to it is the operator's.
	folder := followOwnLink(home, names[0])

	content, err := readGlobalFile(openChecked(filepath.Join(append([]string{folder}, names[1:]...)...)))
	if errors.Is(err, syscall.ELOOP) {
		return nil, fmt.Errorf("%w; link the real file to ~/%s/%s instead", err, DirName, globalContextFileName)
	}

	return content, err
}
