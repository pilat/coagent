package coagenthome

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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

		content, readErr := os.ReadFile(candidate)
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

	content, err := os.ReadFile(settings)
	if err != nil {
		return settings, nil, fmt.Errorf("read global hook settings %s: %w", settings, err)
	}

	return settings, content, nil
}

// GlobalSkills leaves operator-placed symlinks trusted, including links outside the coagent home.
func GlobalSkills() (fs.FS, string, error) {
	return globalSources(skillsDirName)
}

// GlobalSubagents leaves operator-placed symlinks trusted, as global instruction files are.
func GlobalSubagents() (fs.FS, string, error) {
	return globalSources(globalSubagentsDirName)
}

func globalSources(name string) (fs.FS, string, error) {
	directory, err := Join(name)
	if err != nil {
		return nil, "", fmt.Errorf("resolve global %s: %w", name, err)
	}

	return os.DirFS(directory), directory, nil
}
