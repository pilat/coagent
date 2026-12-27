package configapply

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEdit_MasksTheWholeDecoderExcerpt(t *testing.T) {
	for _, value := range []string{"12345678", "123`5678", "123\n5678"} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()
			document := strings.Replace(validDocumentFixture, "private-credential", quotedContent(value), 1)
			document = strings.Replace(
				document,
				"api_key: "+quotedContent(value),
				"api_key: \""+quotedContent(value)+"\"",
				1,
			)
			service, _ := newDocumentService(t, document, []string{value})
			hidden, err := service.Read()
			require.NoError(t, err)
			hidden += "    timeout_sec: x" + placeholderPattern.FindString(hidden) + "\n"
			result, err := service.Edit(t.Context(), 7, hidden)
			require.NoError(t, err)
			assert.Contains(t, result.Refusal, "`[REDACTED]`")
			assert.NotContains(t, result.Refusal, "x123")
		})
	}
}

func TestEdit_MasksExcerptsWithSpacesInTheirTag(t *testing.T) {
	t.Parallel()
	service, _ := newDocumentService(t, editDocumentFixture, nil)
	hidden, err := service.Read()
	require.NoError(t, err)
	hidden += "    timeout_sec: !<tag:example.org,foo%20bar> x" + placeholderPattern.FindString(hidden) + "\n"
	result, err := service.Edit(t.Context(), 7, hidden)
	require.NoError(t, err)
	assert.Contains(t, result.Refusal, "`[REDACTED]`")
	assert.NotContains(t, result.Refusal, "x123456")
}

func TestEdit_EmbeddedExcerptTerminatorDoesNotExposeTheSuffix(t *testing.T) {
	t.Parallel()
	document := strings.Replace(editDocumentFixture, "12345678-8888", "\"a` into123\"", 1)
	service, _ := newDocumentService(t, document, nil)
	hidden, err := service.Read()
	require.NoError(t, err)
	hidden += "    timeout_sec: \"" + placeholderPattern.FindString(hidden) + "\"\n"
	result, err := service.Edit(t.Context(), 7, hidden)
	require.NoError(t, err)
	assert.Contains(t, result.Refusal, "cannot unmarshal !!str `[REDACTED]` into int")
	assert.NotContains(t, result.Refusal, "into123")
}

func TestEdit_MasksEveryExcerptWithoutMergingDiagnostics(t *testing.T) {
	t.Parallel()
	service, _ := newDocumentService(t, editDocumentFixture, nil)
	hidden, err := service.Read()
	require.NoError(t, err)
	placeholder := placeholderPattern.FindString(hidden)
	hidden += "    timeout_sec: \"" + placeholder + "\"\n  - id: second\n    provider: work\n    timeout_sec: \"" + placeholder + "\"\n"
	result, err := service.Edit(t.Context(), 7, hidden)
	require.NoError(t, err)
	assert.Equal(t, 2, strings.Count(result.Refusal, "`[REDACTED]`"))
}
