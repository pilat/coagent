package loader

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/sessionwire"
)

func globalSkillSources(t *testing.T) []sessionwire.SourceFile {
	t.Helper()
	root, directory, err := coagenthome.GlobalSkills()
	require.NoError(t, err)

	return globalTestSources(t, root, directory, sessionwire.ReadSkillFiles)
}

func globalSubagentSources(t *testing.T) []sessionwire.SourceFile {
	t.Helper()
	root, directory, err := coagenthome.GlobalSubagents()
	require.NoError(t, err)

	return globalTestSources(t, root, directory, sessionwire.ReadSubagentFiles)
}

func globalTestSources(
	t *testing.T,
	root fs.FS,
	directory string,
	read sessionwire.SourceReader,
) []sessionwire.SourceFile {
	t.Helper()
	files, err := read(root, ".")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	require.NoError(t, err)

	for index := range files {
		files[index].Path = filepath.Join(directory, filepath.FromSlash(files[index].Path))
	}

	return files
}
