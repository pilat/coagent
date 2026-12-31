package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/environment"
)

func TestCommandMode_PythonImportsFromItsWorkDirectory(t *testing.T) {
	f := newCommandFixture(t)
	require.NoError(
		t,
		os.WriteFile(filepath.Join(f.project, "project_module.py"), []byte("value = 'project module'\n"), 0o600),
	)
	end := f.run(
		t,
		environment.Command{Program: "python3", Script: "import project_module\nprint(project_module.value)"},
	)
	require.NoError(t, end.err)
	assert.Equal(t, 0, end.status, end.stderr)
	assert.Equal(t, "project module\n", end.stdout)
}
