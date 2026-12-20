package sessionbuild

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestBuildStack_ConditionalSearchRegistration(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		search   bool
		agent    string
		register bool
	}{
		{
			name:     "tavily configured registers websearch",
			search:   true,
			register: true,
		},
		{name: "no tools.search omits websearch"},
		{name: "nil unified omits websearch"},
		{name: "enabled false omits websearch"},
		{
			name:   "browser suppresses integrated search",
			search: true,
			agent:  "browser",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reg := tool.NewRegistry()
			registerRemoteTools(reg, BuildInput{
				Record: &sessionwire.SessionRecord{
					ID:        1,
					AgentType: tc.agent,
				},
				Tree: sessionwire.Tree{WebSearch: tc.search},
			})
			if !tc.register {
				assert.NotContains(t, reg.IDs(), "websearch")
				return
			}

			assert.Contains(t, reg.IDs(), "websearch")
			schemas := tool.ToSchemas(reg.List())
			var names []string
			for _, schema := range schemas {
				names = append(names, schema.Name)
			}
			assert.Contains(t, names, "websearch")
		})
	}
}

func TestRemoteTools_ConfigOnlyOnRoots(t *testing.T) {
	t.Parallel()
	for _, parentID := range []int64{0, 7} {
		reg := tool.NewRegistry()
		registerRemoteTools(reg, BuildInput{Record: &sessionwire.SessionRecord{ID: 8, ParentID: parentID}})
		assert.Equal(t, parentID == 0, reg.Get(tool.IDConfigEdit) != nil)
		assert.Equal(t, parentID == 0, reg.Get(tool.IDConfigRead) != nil)
	}
}
