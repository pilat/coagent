package daemon

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/tool"
)

func TestScenario_OneNameInThreeSources(t *testing.T) {
	f := newSourcesFixture(t)
	requests := &sourcesRequests{}
	h := f.harness(t, sourcePrecedenceRespond, requests)
	projectSkill := filepath.Join(f.project, ".claude", "skills", "same", "SKILL.md")
	globalSkill := filepath.Join(f.home, ".coagent", "skills", "same", "SKILL.md")
	projectType := filepath.Join(f.project, ".claude", "agents", "same.md")
	globalType := filepath.Join(f.home, ".coagent", "agents", "same.md")
	for _, source := range []struct {
		label string
		skill string
		agent string
		name  string
	}{
		{
			label: "marketplace", skill: filepath.Join(f.plugin, "skills", "same", "SKILL.md"),
			agent: filepath.Join(f.plugin, "agents", "same.md"), name: "same",
		},
		{label: "global", skill: globalSkill, agent: globalType, name: "plug:same"},
		{label: "project", skill: projectSkill, agent: projectType, name: "plug:same"},
	} {
		writeSourcesFile(t, source.skill, skillDoc(source.name, source.label+" skill", source.label+" skill body."))
		writeSourcesFile(
			t,
			source.agent,
			sourcesAgentDoc(source.name, source.label+" type", source.label+" type prompt."),
		)
	}
	root := h.ask("warm up precedence", "source selected")
	for _, label := range []string{"project", "global", "marketplace"} {
		h.reply(root, "/skill plug:same", "source selected")
		envelopes := loader.ExtractRenderedSkills(lastUserText(h.messages(root)))
		require.Len(t, envelopes, 1)
		assert.Equal(t, "<skill>\n<name>plug:same</name>\n<description>"+label+
			" skill</description>\n---\n"+label+" skill body.\n</skill>", envelopes[0].Envelope)
		h.reply(root, "SELECT_TYPE "+label, "type selected "+label)
		child := h.waitLink(root, "choose-"+label).ChildID
		h.waitDelivered(child)
		assert.Equal(t, "plug:same", h.session(child).AgentType)
		assert.True(t, strings.HasPrefix(providerSystemText(requests.forSession(t, child)[0]), label+" type prompt."))
		switch label {
		case "project":
			f.park(t, projectSkill, "project-skill.md")
			f.park(t, projectType, "project-type.md")
		case "global":
			f.park(t, globalSkill, "global-skill.md")
			f.park(t, globalType, "global-type.md")
		}
	}
}

func sourcePrecedenceRespond(_ string, messages []llmwire.Message) *llmwire.Response {
	if hasUserContaining(messages, "PRECEDENCE_CHILD") {
		return textReply("child selected")
	}
	input := lastUserText(messages)
	for _, label := range []string{"project", "global", "marketplace"} {
		if !strings.Contains(input, "SELECT_TYPE "+label) {
			continue
		}
		id := "choose-" + label
		if toolResultForCallID(messages, id) != nil {
			return textReply("type selected " + label)
		}
		return callReply(id, tool.IDTask, fmt.Sprintf(
			`{"prompt":"PRECEDENCE_CHILD %s","description":"precedence","subagent_type":"plug:same"}`, label))
	}
	return textReply("source selected")
}
