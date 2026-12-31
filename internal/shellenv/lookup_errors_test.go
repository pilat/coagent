package shellenv

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLookPathFromSnapshot_MissingProgramNamesTheExecutables(t *testing.T) {
	snapshot := filepath.Join(t.TempDir(), "snapshot")
	require.NoError(t, os.WriteFile(snapshot, []byte("export PATH=\n"), 0o600))
	_, err := fakeProvider(t).lookPathFromSnapshot(t.Context(), t.TempDir(), snapshot,
		[]string{"missing-first", "missing-second"})
	require.EqualError(t, err, "executable not found: missing-first, missing-second")
}

func TestLookPathFromSnapshot_AShellThatCannotRunKeepsItsOwnError(t *testing.T) {
	snapshot := filepath.Join(t.TempDir(), "snapshot")
	require.NoError(t, os.WriteFile(snapshot, nil, 0o600))
	provider := fakeProvider(t)
	provider.shell = filepath.Join(t.TempDir(), "missing-shell")
	_, err := provider.lookPathFromSnapshot(t.Context(), t.TempDir(), snapshot, []string{"missing-program"})
	require.ErrorContains(t, err, "activated executable lookup")
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.NotContains(t, err.Error(), "executable not found: missing-program")
}

func TestLookPathFromSnapshot_UsesTheFirstAvailableProgram(t *testing.T) {
	workDir := t.TempDir()
	bin := filepath.Join(workDir, "bin")
	require.NoError(t, os.Mkdir(bin, 0o700))
	executable := filepath.Join(bin, "tool")
	require.NoError(t, os.WriteFile(executable, []byte("#!/bin/sh\n"), 0o700))
	snapshot := filepath.Join(t.TempDir(), "snapshot")
	require.NoError(t, os.WriteFile(snapshot, []byte("export PATH=bin\n"), 0o600))
	found, err := fakeProvider(t).lookPathFromSnapshot(t.Context(), workDir, snapshot,
		[]string{"missing-program", "tool"})
	require.NoError(t, err)
	assert.Equal(t, executable, found)
}
