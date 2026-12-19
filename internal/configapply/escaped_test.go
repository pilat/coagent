package configapply

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEdit_RestoresEscapedAndRepeatedValuesVerbatim(t *testing.T) {
	for _, source := range []string{`"private\"credential"`, `'private''credential'`, `"private\u002dcredential"`, `"private\ncredential"`} {
		for _, ending := range []string{"\n", "\r\n", ""} {
			t.Run(source+"/"+ending, func(t *testing.T) {
				t.Parallel()
				document := strings.Replace(validDocumentFixture, "private-credential", source, 1)
				document += "tools:\n  search:\n    provider: tavily\n    api_key: " + source + "\n"
				if ending == "" {
					document = strings.TrimSuffix(document, "\n")
				} else {
					document = strings.ReplaceAll(document, "\n", ending)
				}
				service, path := newDocumentService(t, document, nil)
				hidden, err := service.Read()
				require.NoError(t, err)
				placeholders := placeholderPattern.FindAllString(hidden, -1)
				require.Len(t, placeholders, 2)
				assert.Equal(t, placeholders[0], placeholders[1])
				result, err := service.Edit(t.Context(), 7, hidden)
				require.NoError(t, err)
				assert.Empty(t, result.Refusal)
				actual, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, document, string(actual))
			})
		}
	}
}
