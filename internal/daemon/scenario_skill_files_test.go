package daemon

import (
	"encoding/json"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/loader"
)

func TestHarnessScenario_AGlobalSkillsScriptRunsFromItsCopy(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	skillDir := filepath.Join(home, ".coagent", "skills", "walk")
	require.NoError(t, os.MkdirAll(filepath.Join(skillDir, "scripts"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(skillDir, "SKILL.md"),
		[]byte(skillDoc("walk", "Read the reference", "Run scripts/run.sh.")), 0o600))
	reference := "reference from the global skill\n"
	require.NoError(t, os.WriteFile(filepath.Join(skillDir, "reference.md"), []byte(reference), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(skillDir, "scripts", "run.sh"),
		[]byte("#!/bin/sh\ncd -- \"$(dirname -- \"$0\")/..\"\ncat reference.md\n"), 0o700))

	h := newHarness(t, harnessOptions{respond: globalSkillScriptRespond})
	root := h.ask("warm up", "work done")
	h.reply(root, "/skill walk run the reference", "global script complete")
	messages := h.messages(root)
	folder := globalSkillScenarioFolder(messages)
	require.NotEmpty(t, folder, "the activated global skill envelope must name its copied folder")
	assert.NotEqual(t, skillDir, folder, "the script must run from the project copy")
	assert.True(t, filepath.IsAbs(folder))
	run := toolResultForCallID(messages, "run-global-script")
	require.NotNil(t, run)
	assert.Contains(t, run.Content, strings.TrimSpace(reference))
	for _, name := range []string{"SKILL.md", "reference.md", "scripts/run.sh"} {
		original, err := os.ReadFile(filepath.Join(skillDir, name))
		require.NoError(t, err)
		copied, err := os.ReadFile(filepath.Join(folder, name))
		require.NoError(t, err)
		assert.Equal(t, original, copied)
	}
}

func globalSkillScriptRespond(_ string, messages []llmwire.Message) *llmwire.Response {
	if !hasUserContaining(messages, "<name>walk</name>") {
		return textReply("work done")
	}
	if toolResultForCallID(messages, "run-global-script") != nil {
		return textReply("global script complete")
	}
	folder := globalSkillScenarioFolder(messages)
	if folder == "" {
		return textReply("global script complete")
	}
	params, err := json.Marshal(map[string]string{
		"command": "'" + filepath.Join(folder, "scripts", "run.sh") + "'",
	})
	if err != nil {
		return textReply("encode command failed: " + err.Error())
	}

	return callReply("run-global-script", "bash", string(params))
}

func globalSkillScenarioFolder(messages []llmwire.Message) string {
	pattern := regexp.MustCompile(
		`(?m)^The skill's files are in (.+)\. Relative paths in the text below start there\.$`,
	)
	for _, message := range messages {
		for _, skill := range loader.ExtractRenderedSkills(message.Content) {
			if skill.Name != "walk" {
				continue
			}
			match := pattern.FindStringSubmatch(skill.Envelope)
			if len(match) == 2 {
				return html.UnescapeString(match[1])
			}
		}
	}

	return ""
}
