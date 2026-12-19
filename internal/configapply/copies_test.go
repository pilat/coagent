package configapply

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRead_NewKeyHidesEveryLongCopy(t *testing.T) {
	for _, extra := range []string{
		"# backup 12345678-8888\n",
		"    base_url: https://example.invalid/?k=12345678-8888\n",
		"# decoded second-second\n",
	} {
		t.Run(extra, func(t *testing.T) {
			t.Parallel()
			value := "12345678-8888"
			if strings.Contains(extra, "second-second") {
				value = `"second\u002dsecond"`
			}
			document := strings.Replace(validDocumentFixture, "private-credential", value, 1) + extra
			service, _ := newDocumentService(t, document, nil)
			hidden, err := service.Read()
			require.NoError(t, err)
			assert.NotContains(t, hidden, "12345678-8888")
			assert.NotContains(t, hidden, "second-second")
			restored, known := restore(hidden, mustHiddenValues(service, document))
			assert.True(t, known)
			assert.Equal(t, document, restored)
		})
	}
}

func TestHide_CollectsSourcesBeforeReplacing(t *testing.T) {
	t.Parallel()
	service := New(nil, []string{"12345678-8888"}, nil)
	document := "api_key: 12345678-8888-8888\n# 12345678-8888-8888\n"
	hidden, values := service.hide(document)
	assert.Equal(t, 2, strings.Count(hidden, placeholderPattern.FindString(hidden)))
	for _, value := range values {
		assert.NotContains(t, value, "<secret:")
	}
	restored, known := restore(hidden, values)
	assert.True(t, known)
	assert.Equal(t, document, restored)
}

func mustHiddenValues(service *Service, document string) map[string]string {
	_, values := service.hide(document)
	return values
}
