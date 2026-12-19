package session

import (
	"strings"

	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func (s *Session) renderSessionHelp() string {
	// Mirrors controllerapi.SessionCommands, which session may not import; a test pins the two together.
	lines := []string{
		"## Session commands",
		"`" + sessionwire.StatusCommand + "` — Show session status",
		"`/stop` — Stop the current run",
		"`/clear` — Start a fresh session",
		"`/kill` — Close this session",
		"`" + sessionwire.CompactCommand + " [focus]` — Compact the context",
		"`" + sessionwire.SchedulesCommand + "` — List schedules",
		"`/budget <request>` — Arm, inspect or clear a one-shot cost/wall-time checkpoint",
		"`/config <request>` — Change the daemon configuration or MCP servers",
	}

	if s.loader == nil {
		return strings.Join(lines, "\n")
	}

	for _, skill := range s.loader.ListUserInvocableSkills() {
		line := "`" + tool.SkillCommand + " " + skill.Name + "`"
		if skill.Description != "" {
			line += " — " + skill.Description
		}

		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}
