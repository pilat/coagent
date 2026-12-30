package configops

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSectionEdit_KeepsTheMergeKeyOfANeighbour(t *testing.T) {
	for _, test := range []struct {
		name, document, neighbour string
		edit                      func([]byte) ([]byte, error)
	}{
		{name: "providers", document: "providers:\n  first: &first {driver: openai}\n  second: {<<: *first, catalog: other}\n", neighbour: "second: {<<: *first, catalog: other}", edit: func(doc []byte) ([]byte, error) {
			return PutProvider(doc, ProviderEdit{Name: "third", Driver: "openai"})
		}},
		{name: "models", document: anchoredModels, neighbour: "{<<: *first, id: second, provider: other}", edit: func(doc []byte) ([]byte, error) {
			return PutModel(doc, ModelEdit{ID: "third", Provider: "main"})
		}},
		{name: "box", document: "box:\n  image: team/box:1\n  secrets: &first {}\n  environment: {<<: *first, REGION: eu}\n", neighbour: "environment: {<<: *first, REGION: eu}", edit: func(doc []byte) ([]byte, error) {
			return SetBoxImage(doc, "team/box:2")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			out, err := test.edit([]byte(test.document))
			require.NoError(t, err)
			assert.Contains(t, string(out), test.neighbour)
			assert.NotContains(t, string(out), "!!merge")
		})
	}
}

func TestSectionEdit_KeepsExplicitMergeTags(t *testing.T) {
	for _, key := range []string{`!!merge "<<"`, "!!merge <<"} {
		for _, test := range []struct {
			name, document string
			edit           func([]byte) ([]byte, error)
		}{
			{name: "providers", document: "providers:\n  first: &defaults {driver: openai}\n  second:\n    MERGE: *defaults\n    catalog: other\n", edit: func(doc []byte) ([]byte, error) {
				return PutProvider(doc, ProviderEdit{Name: "third", Driver: "openai"})
			}},
			{name: "models", document: "models:\n  - &defaults {id: first, provider: main}\n  - id: second\n    MERGE: *defaults\n", edit: func(doc []byte) ([]byte, error) {
				return PutModel(doc, ModelEdit{ID: "third", Provider: "main"})
			}},
			{name: "box", document: "box:\n  image: team/box:1\n  secrets: &defaults {}\n  environment:\n    MERGE: *defaults\n    REGION: eu\n", edit: func(doc []byte) ([]byte, error) {
				return SetBoxImage(doc, "team/box:2")
			}},
		} {
			t.Run(test.name+"/"+key, func(t *testing.T) {
				t.Parallel()
				document := strings.ReplaceAll(test.document, "MERGE", key)
				out, err := test.edit([]byte(document))
				require.NoError(t, err)
				assert.Contains(t, string(out), key+": *defaults")
			})
		}
	}
}
