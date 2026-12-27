package processsupervisor

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractTail_KeepsTheEndOfALineLongerThanTheBudget(t *testing.T) {
	for _, ending := range []string{"", "\n", "\n\n", "\n\n\n", "\r\n\r\n"} {
		for _, character := range []string{"x", "界"} {
			t.Run(character+"/"+strings.ReplaceAll(ending, "\n", "LF"), func(t *testing.T) {
				t.Parallel()
				path := filepath.Join(t.TempDir(), "output")
				content := strings.Repeat(character, 100) + "END" + ending
				require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
				text, truncated, ok := ExtractTail(path, 50, 32)
				require.True(t, ok)
				assert.True(t, truncated)
				assert.LessOrEqual(t, len(text), 32)
				assert.True(t, utf8.ValidString(text))
				assert.True(t, strings.HasSuffix(text, "END"), "tail: %q", text)
				assert.True(t, strings.HasSuffix(strings.TrimSpace(content), text))
			})
		}
	}
	t.Run("exact budget", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "output")
		content := strings.Repeat("x", 32)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		text, truncated, ok := ExtractTail(path, 50, 32)
		assert.True(t, ok)
		assert.False(t, truncated)
		assert.Equal(t, content, text)
	})
	t.Run("text lines before trailing blank lines", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "output")
		lines := make([]string, 100)
		for i := range lines {
			lines[i] = strconv.Itoa(i + 1)
		}
		content := strings.Join(lines, "\n") + "\n" + strings.Repeat("\n", 51)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		text, truncated, ok := ExtractTail(path, 50, 8192)
		require.True(t, ok)
		assert.True(t, truncated)
		assert.Equal(t, strings.Join(lines[50:], "\n"), text)
		assert.LessOrEqual(t, len(text), 8192)
	})
}
