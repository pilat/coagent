package configapply

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRead_HidesURLPasswordsEverywhere(t *testing.T) {
	for _, extra := range []string{
		"    base_url: https://user:12345678-8888@example.invalid/\n",
		"tools:\n  search:\n    base_url: https://user:second-second@example.invalid/\n",
		"marketplaces:\n  - url: https://user:12345678-8888@example.invalid/\n",
		"# https://user:second-second@example.invalid/\n",
		"# https://user:tiny@example.invalid/\n",
	} {
		t.Run(extra, func(t *testing.T) {
			t.Parallel()
			document := validDocumentFixture + extra
			service, _ := newDocumentService(t, document, nil)
			hidden, err := service.Read()
			require.NoError(t, err)
			for _, value := range []string{"12345678-8888", "second-second", "tiny"} {
				assert.NotContains(t, hidden, value)
			}
			restored, known := restore(hidden, mustHiddenValues(service, document))
			assert.True(t, known)
			assert.Equal(t, document, restored)
		})
	}
}

func TestHide_URLPasswordReferencesStayLiteral(t *testing.T) {
	t.Parallel()
	document := "# https://user:${FIRST}${SECOND}@example.invalid/\n"
	service := New(nil, nil, nil)
	hidden, _ := service.hide(document)
	assert.Equal(t, document, hidden)
	assert.Contains(t, hidden, "${FIRST}")
}
