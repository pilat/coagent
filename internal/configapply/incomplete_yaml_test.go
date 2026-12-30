package configapply

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestMask_IncompleteYAMLRedactsQuotedRefusalTextFromEverySource(t *testing.T) {
	value := strings.Repeat("fresh", 4)
	key := base64.StdEncoding.EncodeToString([]byte("api_key"))
	document := "!!binary " + key + ": " + value + "\nbroken: *" + value + "\n"
	_, complete := config.ReadCredentials([]byte(document))
	require.False(t, complete)
	for source, name := range []string{"saved", "booted", "refused"} {
		for _, quote := range []string{"'", "\"", "`"} {
			t.Run(name+quote, func(t *testing.T) {
				t.Parallel()
				documents := [][]byte{[]byte("box: {image: team/box}\n"), nil, nil}
				documents[source] = []byte(document)
				text := "unknown anchor " + quote + value + quote + " referenced"
				assert.Contains(t, text, value, "positive control")
				service := New(nil, nil, nil)
				mask := service.mask(nil, documents...)
				assert.Equal(t, "unknown anchor "+quote+maskedText+quote+" referenced", mask(text))
			})
		}
	}
}

func TestMask_IncompleteYAMLKeepsDiagnosticsAndHandlesEscapedQuotes(t *testing.T) {
	for _, quote := range []string{"'", "\""} {
		t.Run(quote, func(t *testing.T) {
			t.Parallel()
			service := New(nil, nil, nil)
			mask := service.mask(nil, []byte("broken: [\n"))
			value := strings.Repeat("fresh", 4)
			text := "reason " + quote + value + "\\" + quote + "tail" + quote
			assert.Equal(t, "reason "+quote+maskedText+quote, mask(text))
			plain := "yaml: line 14: mapping values are not allowed in this context"
			assert.Equal(t, plain, mask(plain))
		})
	}
}

func TestMask_CompleteYAMLKeepsUnrelatedQuotedNames(t *testing.T) {
	t.Parallel()
	service := New(nil, nil, nil)
	mask := service.mask(nil, []byte("box: {image: team/box}\n"))
	text := "the project 'available' is not registered"
	assert.Equal(t, text, mask(text))
}

func TestMask_IncompleteYAMLStillMasksWholeKnownValues(t *testing.T) {
	t.Parallel()
	value := strings.Repeat("before", 3) + "'" + strings.Repeat("middle", 3) + "'" + strings.Repeat("after", 3)
	service := New(nil, []string{value}, nil)
	mask := service.mask(nil, []byte("broken: [\n"))
	assert.Equal(t, "the box refused "+maskedText, mask("the box refused "+value))
}

func TestConfiguration_IncompleteYAMLHidesAnAliasNamedAfterANewCredential(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	value := strings.Repeat("fresh", 4)
	key := base64.StdEncoding.EncodeToString([]byte("api_key"))
	document := strings.Replace(f.document(t), "api_key: \""+f.literal+"\"", "!!binary "+key+": "+value, 1)
	document += "broken: *" + value + "\n"
	_, raw := config.ParseUnifiedConfig([]byte(document))
	require.ErrorContains(t, raw, value, "positive control")
	f.write(t, document)
	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.NotContains(t, configurationText(t, current), value)
	assert.Contains(t, current.Problem, "unknown anchor '"+maskedText+"'")
	_, err = f.service.Save(t.Context(), current.Revision, Change{})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), value)
	assert.Contains(t, err.Error(), "unknown anchor '"+maskedText+"'")
}
