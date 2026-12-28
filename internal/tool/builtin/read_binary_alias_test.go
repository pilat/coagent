package builtin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadTool_ClassifiesBinaryAliasesByRealPath(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		target string
		alias  string
		binary bool
	}{
		{name: "binary extension aliases text", target: "notes.txt", alias: "alias.bin"},
		{name: "text extension aliases binary", target: "printable.bin", alias: "alias.txt", binary: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, test.target), []byte("printable content\n"), 0o600))
			alias := filepath.Join(dir, test.alias)
			require.NoError(t, os.Symlink(test.target, alias))

			result, err := newReadTool(dir, nil).Execute(t.Context(), mustJSON(t, readParams{FilePath: alias}))
			if test.binary {
				require.EqualError(t, err, "cannot read binary file: "+alias)
				assert.Nil(t, result)

				return
			}

			require.NoError(t, err)
			assert.Contains(t, result.Output, "1| printable content")
		})
	}
}
