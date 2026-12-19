package configapply

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRead_DocumentedLimitationsRemainVisible(t *testing.T) {
	for _, document := range []string{
		"api_key: tiny\n# tiny\n",
		"marketplaces:\n  - url: https://example.invalid/?key=tiny\n",
		"marketplaces:\n  - url: https://tiny@example.invalid/\n",
		"broken: [\napi_key: !!str tiny\n",
	} {
		t.Run(document, func(t *testing.T) {
			t.Parallel()
			service, _ := newDocumentService(t, document, nil)
			hidden, err := service.Read()
			require.NoError(t, err)
			assert.Contains(t, hidden, "tiny")
		})
	}
}
