package configapply

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/pilat/coagent/internal/config"
)

func TestHide_EveryShapeOfAKeyLine(t *testing.T) {
	for _, line := range []string{
		"api_key: tiny", "api_key: tiny # comment", "api_key: tiny\r\n",
		`api_key: 'ti''ny'`, `api_key: "ti\"ny"`, `api_key: "ti\u006ey"`,
		`{api_key: tiny, driver: openai}`, `{driver: openai, api_key: tiny}`,
		`{"api_key": "tiny"}`, `{'bot_token': 'tiny'}`, `# api_key: tiny`,
		"api_key: ${FIRST}", "api_key: ${FIRST}${SECOND}", "api_key: prefix-${FIRST}",
		"api_key:", "api_key: # comment", "bot_token: tiny", "api_key: tiny\nmodel: tiny",
	} {
		t.Run(line, func(t *testing.T) {
			t.Parallel()
			service := New(nil, nil, nil)
			hidden, values := service.hide(line)
			restored, known := restore(hidden, values)
			assert.True(t, known)
			assert.Equal(t, line, restored)
			if strings.Contains(line, "tiny") || strings.Contains(line, `ti\`) || strings.Contains(line, "ti''") ||
				strings.Contains(line, "prefix-") {
				assert.Contains(t, hidden, "<secret:")
			} else {
				assert.Equal(t, line, hidden)
			}
			if strings.Contains(line, "model: tiny") {
				assert.Contains(t, hidden, "model: tiny")
			}
		})
	}
}

func TestRead_RefusesACredentialItCannotHide(t *testing.T) {
	for _, value := range []string{
		"|\n      private-credential", "\n      private-credential", "&key private-credential",
		"!!str private-credential", "private-credential extra", `"private-` + "\n      credential\"",
		"private-credential,extra", `"pri\` + "\n      vate-credential\"",
	} {
		for _, registered := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/registered=%t", value, registered), func(t *testing.T) {
				t.Parallel()
				document := "providers:\n  work:\n    api_key: " + value + "\n"
				var values []string
				if registered {
					credentials, ok := config.ReadCredentials([]byte(document))
					require.True(t, ok)
					values = []string{credentials[0].Value}
				}
				service, _ := newDocumentService(t, document, values)
				hidden, err := service.Read()
				if registered && !strings.Contains(value, "private-\n") && !strings.Contains(value, "pri\\\n") {
					require.NoError(t, err)
					assert.Contains(t, hidden, "<secret:")
					var parsed any
					require.NoError(t, yaml.Unmarshal([]byte(hidden), &parsed))
					return
				}
				require.ErrorContains(t, err, "providers.work.api_key")
				assert.Empty(t, hidden)
				assert.NotContains(t, err.Error(), "private-")
			})
		}
	}
}

func TestPlaceholder_DiffersBetweenProcesses(t *testing.T) {
	t.Parallel()
	first := New(nil, nil, nil)
	second := New(nil, nil, nil)
	a, _ := first.hide("api_key: tiny")
	b, _ := second.hide("api_key: tiny")
	assert.NotEqual(t, a, b)
	c, _ := first.hide("api_key: tiny")
	assert.Equal(t, a, c)
}

func FuzzHideRestoreKeepsEveryByte(f *testing.F) {
	for _, document := range []string{"", "api_key: tiny\r\n", "# registered-secret", `api_key: "registered-secret-suffix"`} {
		f.Add(document)
	}
	f.Fuzz(func(t *testing.T, document string) {
		if placeholderPattern.MatchString(document) {
			return
		}
		service := New(nil, []string{"registered-secret", "registered"}, nil)
		hidden, values := service.hide(document)
		restored, known := restore(hidden, values)
		assert.True(t, known)
		assert.Equal(t, document, restored)
	})
}
