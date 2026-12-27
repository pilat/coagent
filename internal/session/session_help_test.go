package session

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

// /help mirrors the one command table, so it cannot advertise a command the daemon does not
// handle as session input (manager navigation such as /switch) or miss one it does.
func TestRenderSessionHelp_ListsTheCommandTable(t *testing.T) {
	want := []string{"## Session commands"}

	for _, command := range controllerapi.SessionCommands {
		if command.Name == controllerapi.CommandHelp || command.Name == controllerapi.CommandSkill {
			continue
		}

		usage := command.Name
		if command.ArgumentHint != "" {
			usage += " " + command.ArgumentHint
		}

		want = append(want, "`"+usage+"` — "+command.Description)
	}

	help := (&Session{}).renderSessionHelp()
	assert.Equal(t, strings.Join(want, "\n"), help)
	assert.NotContains(t, help, "/switch", "manager navigation is not session input")
}

// Packages that dispatch a command may not import controllerapi, so their literals are pinned here.
func TestDispatchedCommandLiterals_MatchTheCommandTable(t *testing.T) {
	dispatched := map[string]string{
		controllerapi.CommandStatus:    sessionwire.StatusCommand,
		controllerapi.CommandHelp:      sessionwire.HelpCommand,
		controllerapi.CommandSchedules: sessionwire.SchedulesCommand,
		controllerapi.CommandCompact:   sessionwire.CompactCommand,
		controllerapi.CommandStop:      stopCommand,
		controllerapi.CommandClear:     clearCommand,
		controllerapi.CommandKill:      killCommand,
		controllerapi.CommandBudget:    tool.BudgetCommand,
		controllerapi.CommandConfig:    tool.ConfigCommand,
		controllerapi.CommandSkill:     tool.SkillCommand,
	}

	table := make([]string, 0, len(controllerapi.SessionCommands))
	for _, command := range controllerapi.SessionCommands {
		table = append(table, command.Name)
		assert.Equal(t, command.ReadOnly, sessionwire.IsLoopCommand(command.Name), command.Name)
	}

	assert.ElementsMatch(t, table, slices.Collect(maps.Keys(dispatched)), "a table command lacks a literal")

	for want, literal := range dispatched {
		assert.Equal(t, want, literal)
	}
}
