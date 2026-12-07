package backgroundprocess

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadTail(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{name: "text", data: []byte("first\nsecond\n")},
		{name: "binary", data: []byte{0xff, 0x80, 0x00, '\r', 0xfe}},
		{name: "long line", data: []byte(strings.Repeat("x", 20000))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "output")
			require.NoError(t, os.WriteFile(path, tc.data, 0o600))
			for _, limit := range []int64{2, int64(len(tc.data)), int64(len(tc.data) + 10)} {
				got, omitted, err := ReadTail(path, limit)
				require.NoError(t, err)
				assert.LessOrEqual(t, int64(len(got)), limit)
				wantOmitted := max(int64(len(tc.data))-limit, 0)
				assert.Equal(t, wantOmitted, omitted)
				assert.Equal(t, tc.data[wantOmitted:], got)
			}
		})
	}

	t.Run("empty file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "output")
		require.NoError(t, os.WriteFile(path, nil, 0o600))
		got, omitted, err := ReadTail(path, 10)
		require.NoError(t, err)
		assert.Empty(t, got)
		assert.Zero(t, omitted)
	})
	t.Run("missing file", func(t *testing.T) {
		_, _, err := ReadTail(filepath.Join(t.TempDir(), "gone"), 10)
		require.ErrorIs(t, err, os.ErrNotExist)
	})
	t.Run("directory", func(t *testing.T) {
		_, _, err := ReadTail(t.TempDir(), 10)
		require.Error(t, err)
	})
}
