package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestAgent_ListSkillsMergesItsSources(t *testing.T) {
	script, build := newScriptedServer(t)
	project := t.TempDir()
	<-script.controls
	script.controls <- treeMessage(t, sessionwire.Tree{
		WorkDir: project,
		Sandbox: &sessionwire.Sandbox{},
	})
	script.onSources = func(_ context.Context, sessionID int64) (sessionwire.Sources, error) {
		assert.Equal(t, int64(17), sessionID)
		return sessionwire.Sources{Skills: skillListingSources()}, nil
	}
	directory := filepath.Join(project, ".claude", "skills")
	for _, skill := range []struct {
		name        string
		description string
	}{
		{
			name:        "project-guide",
			description: "Project guide",
		},
		{
			name:        "plug:same",
			description: "Project wins",
		},
	} {
		writeListingSkill(t, filepath.Join(directory, skill.name), skillListingDocument(skill.name, skill.description))
	}
	writeListingSkill(t, filepath.Join(directory, "hidden"),
		[]byte("---\nname: hidden\ndescription: Hidden from people\nuser-invocable: false\n---\nFixture body.\n"))
	outside := t.TempDir()
	writeListingSkill(t, outside, skillListingDocument("linked-guide", "Linked guide"))
	require.NoError(t, os.Symlink(outside, filepath.Join(directory, "linked-guide")))
	server := &readAnswersServer{
		scriptedServer: script,
		results:        make(chan *agentv1.AnswerRequest, 1),
	}
	cancel, done := startAgent(t, New(server, build))
	script.controls <- &agentv1.AttachResponse{
		RequestId: 5,
		Message: &agentv1.AttachResponse_ListSkills{ListSkills: &agentv1.ListSkills{
			SessionId: 17,
		}},
	}
	answer := receive(t, server.results)
	assert.Equal(t, uint64(5), answer.GetRequestId())
	require.Empty(t, answer.GetError())
	assert.Equal(t, []*agentv1.Skill{
		{
			Name:        "global-guide",
			Description: "Global guide",
		},
		{
			Name:        "plug:market-guide",
			Description: "Marketplace guide",
		},
		{
			Name:        "plug:same",
			Description: "Project wins",
		},
		{
			Name:        "project-guide",
			Description: "Project guide",
		},
	}, answer.GetSkills())
	cancel()
	receive(t, done)
}

func skillListingSources() []sessionwire.SourceFile {
	return []sessionwire.SourceFile{
		{
			Name:    "market-guide",
			Plugin:  "plug",
			Path:    "market/market-guide/SKILL.md",
			Content: skillListingDocument("market-guide", "Marketplace guide"),
		},
		{
			Name:    "same",
			Plugin:  "plug",
			Path:    "market/same/SKILL.md",
			Content: skillListingDocument("same", "Marketplace loses"),
		},
		{
			Name:    "global-guide",
			Path:    "global/global-guide/SKILL.md",
			Content: skillListingDocument("global-guide", "Global guide"),
		},
		{
			Name:    "same",
			Path:    "global/same/SKILL.md",
			Content: skillListingDocument("plug:same", "Global loses"),
		},
	}
}

func skillListingDocument(name, description string) []byte {
	return []byte("---\nname: " + name + "\ndescription: " + description + "\n---\nFixture body.\n")
}

func writeListingSkill(t *testing.T, directory string, content []byte) {
	t.Helper()
	require.NoError(t, os.MkdirAll(directory, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(directory, "SKILL.md"), content, 0o600))
}
