package configapply

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/configops"
)

const validDocumentFixture = "providers:\n  work:\n    driver: anthropic\n    api_key: private-credential\nmodels:\n  - id: example\n    provider: work\n"

type recordingDocumentOps struct {
	configops.Service
	document string
}

type documentEditCase struct {
	name     string
	document string
	want     string
}

func (o *recordingDocumentOps) StageDocument(document []byte) (*configops.Staged, configops.Verdict) {
	o.document = string(document)
	return nil, configops.Reject("", errors.New("broken document"))
}

func TestEdit_PlaceholderDeletedDuplicatedMovedUnknown(t *testing.T) {
	for _, tc := range documentEdits() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			service, path := newDocumentService(t, validDocumentFixture, nil)
			hidden, err := service.Read()
			require.NoError(t, err)
			placeholder := placeholderPattern.FindString(hidden)
			document := strings.ReplaceAll(tc.document, "<current>", placeholder)
			result, err := service.Edit(t.Context(), 7, document)
			require.NoError(t, err)
			assert.Empty(t, result.Refusal)
			assert.NotEmpty(t, result.Summary)
			actual, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(actual))
		})
	}
}

func TestEdit_UnknownPlaceholderKeepsTheCurrentFile(t *testing.T) {
	t.Parallel()
	service, path := newDocumentService(t, validDocumentFixture, nil)
	document := strings.ReplaceAll(validDocumentFixture, "private-credential", "<secret:000000000000>")
	result, err := service.Edit(t.Context(), 7, document)
	require.NoError(t, err)
	assert.Contains(t, result.Refusal, "stands for no current value")
	actual, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, validDocumentFixture, string(actual))
}

func TestEdit_StalePlaceholderKeepsTheChangedFile(t *testing.T) {
	t.Parallel()
	service, path := newDocumentService(t, validDocumentFixture, nil)
	hidden, err := service.Read()
	require.NoError(t, err)
	current := strings.ReplaceAll(validDocumentFixture, "private-credential", "changed-credential")
	require.NoError(t, os.WriteFile(path, []byte(current), 0o600))
	result, err := service.Edit(t.Context(), 7, hidden)
	require.NoError(t, err)
	assert.Contains(t, result.Refusal, "stands for no current value")
	actual, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, current, string(actual))
}

func TestEdit_EmptyDocumentKeepsTheCurrentFile(t *testing.T) {
	t.Parallel()
	service, path := newDocumentService(t, validDocumentFixture, nil)
	_, err := service.Edit(t.Context(), 7, "")
	require.EqualError(t, err, "document is required")
	actual, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, validDocumentFixture, string(actual))
}

func TestRead_ShowsADocumentThatIsNotYAML(t *testing.T) {
	t.Parallel()
	document := "# repair me\r\napi_key: \"ti\\\"ny\"\r\nbroken: [\r\nbot_token: tiny"
	service, _ := newDocumentService(t, document, nil)
	ops := &recordingDocumentOps{Service: service.ops}
	service.ops = ops
	hidden, err := service.Read()
	require.NoError(t, err)
	assert.NotContains(t, hidden, "tiny")
	assert.NotContains(t, hidden, `ti\"ny`)
	result, err := service.Edit(t.Context(), 7, hidden)
	require.NoError(t, err)
	assert.Contains(t, result.Refusal, "broken document")
	assert.Equal(t, document, ops.document)
}

func TestEdit_RefusalQuotesNoRestoredSecret(t *testing.T) {
	for _, source := range []string{`"private-credential"`, `"priv\u0061te-credential"`, `"priv\"ate-credential"`, `'priv''ate-credential'`, `"priv\nate-credential"`} {
		for _, field := range []string{"timeout_sec", "driver", "provider"} {
			t.Run(source+"/"+field, func(t *testing.T) {
				t.Parallel()
				document := strings.Replace(validDocumentFixture, "private-credential", source, 1)
				service, path := newDocumentService(t, document, nil)
				hidden, err := service.Read()
				require.NoError(t, err)
				placeholder := placeholderPattern.FindString(hidden)
				switch field {
				case "driver":
					hidden = strings.Replace(
						hidden,
						"driver: anthropic",
						"driver: "+source[:1]+placeholder+source[len(source)-1:],
						1,
					)
				case "provider":
					hidden = strings.Replace(
						hidden,
						"provider: work",
						"provider: "+source[:1]+placeholder+source[len(source)-1:],
						1,
					)
				default:
					hidden += "    timeout_sec: " + source[:1] + placeholder + source[len(source)-1:] + "\n"
				}
				result, err := service.Edit(t.Context(), 7, hidden)
				require.NoError(t, err)
				require.NotEmpty(t, result.Refusal)
				assert.NotContains(t, result.Refusal, "priv")
				assert.NotContains(t, result.Refusal, placeholder)
				actual, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, document, string(actual))
			})
		}
	}
}

func newDocumentService(t *testing.T, document string, registered []string) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(document), 0o600))
	return New(configops.New(path, filepath.Join(dir, "secrets")), registered), path
}

func TestEdit_CancellationDoesNotClaimOrWrite(t *testing.T) {
	t.Parallel()
	service, path := newDocumentService(t, validDocumentFixture, nil)
	hidden, err := service.Read()
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = service.Edit(ctx, 7, hidden)
	require.ErrorIs(t, err, context.Canceled)
	actual, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, validDocumentFixture, string(actual))
	assert.False(t, service.claimed)
}

func TestEdit_RepairsCurrentDocumentThatReadCannotHide(t *testing.T) {
	t.Parallel()
	current := strings.Replace(
		validDocumentFixture,
		"api_key: private-credential",
		"api_key: |\n      private-credential",
		1,
	)
	service, path := newDocumentService(t, current, nil)
	_, err := service.Read()
	require.ErrorContains(t, err, "providers.work.api_key")

	result, err := service.Edit(t.Context(), 7, validDocumentFixture)
	require.NoError(t, err)
	assert.Empty(t, result.Refusal)
	assert.NotEmpty(t, result.Summary)
	actual, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, validDocumentFixture, string(actual))
}

func documentEdits() []documentEditCase {
	hidden := strings.ReplaceAll(validDocumentFixture, "private-credential", "<current>")
	moved := strings.Replace(hidden, "driver: anthropic", "driver: anthropic\n    base_url: <current>", 1)
	moved = strings.Replace(moved, "api_key: <current>", "api_key: replacement", 1)

	return []documentEditCase{
		{
			name:     "unchanged",
			document: hidden,
			want:     validDocumentFixture,
		},
		{
			name:     "deleted",
			document: strings.ReplaceAll(hidden, "<current>", "new-key"),
			want:     strings.ReplaceAll(validDocumentFixture, "private-credential", "new-key"),
		},
		{
			name:     "duplicated",
			document: hidden + "tools:\n  search:\n    provider: tavily\n    api_key: <current>\n",
			want:     validDocumentFixture + "tools:\n  search:\n    provider: tavily\n    api_key: private-credential\n",
		},
		{
			name:     "moved",
			document: moved,
			want:     strings.ReplaceAll(moved, "<current>", "private-credential"),
		},
	}
}
