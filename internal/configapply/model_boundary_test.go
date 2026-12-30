package configapply

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModelConfiguration_InvalidSecretsKeepsTheMergedReadAndEditBoundary(t *testing.T) {
	for _, action := range []string{"read", "invalid candidate", "valid candidate"} {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			value := strings.Repeat("runtime", 3)
			document := strings.Replace(validDocumentFixture, "private-credential", value, 1)
			service, path := newDocumentService(t, document, nil)
			secrets := filepath.Join(filepath.Dir(path), "secrets")
			require.NoError(t, os.WriteFile(secrets, []byte("BROKEN='\n"), 0o600))
			if action == "read" {
				hidden, err := service.Read()
				require.NoError(t, err)
				assert.Contains(t, hidden, "<secret:")
				assert.NotContains(t, hidden, value)
			} else {
				candidate := document
				if action == "invalid candidate" {
					candidate = "providers: {}\n"
				}
				result, err := service.Edit(t.Context(), 7, candidate)
				require.NoError(t, err)
				if action == "invalid candidate" {
					assert.Contains(
						t,
						result.Refusal,
						"complete replacement configuration must include at least one model",
					)
				} else {
					assert.Contains(t, result.Refusal, "not valid dotenv syntax")
				}
				assert.Empty(t, result.Summary)
			}
			actual, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, document, string(actual))
			assert.Empty(t, service.Restart())
		})
	}
}
