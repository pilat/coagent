package builtin

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestTaskToolCatalogKeepsTaggedModelsInConfigurationOrder(t *testing.T) {
	t.Parallel()
	models := []sessionwire.CatalogModel{
		{
			ID:   "second",
			Name: "Second",
			Tags: []string{"coding"},
		},
		{
			ID:   "untagged",
			Name: "Hidden",
		},
		{
			ID:   "first",
			Name: "First",
			Tags: []string{"fast"},
		},
	}
	impl := newTestTaskTool(nil, 1, nil, models, sessionwire.Browser{}, false)
	description := impl.Description()
	assert.NotContains(t, description, "untagged")
	assert.Contains(t, description, "- second: Second (tags: coding)\n- first: First (tags: fast)\n")
	assert.Equal(t, 1, strings.Count(description, "- second:"))
}
