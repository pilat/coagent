package controllerapi

import "strings"

// Slash commands the daemon handles when they arrive as session input.
const (
	CommandStatus    = "/status"
	CommandHelp      = "/help"
	CommandSchedules = "/schedules"
	CommandCompact   = "/compact"
	CommandStop      = "/stop"
	CommandClear     = "/clear"
	CommandKill      = "/kill"
	CommandBudget    = "/budget"
	CommandConfig    = "/config"
	CommandSkill     = "/skill"
)

// SessionCommands lists every slash command the daemon handles as session input, in display order.
var SessionCommands = []SessionCommand{
	{Name: CommandStatus, Description: "Show session status", ReadOnly: true, Immediate: true},
	{Name: CommandStop, Description: "Stop the current run", Immediate: true},
	{Name: CommandClear, Description: "Start a fresh session", Immediate: true},
	{Name: CommandKill, Description: "Close this session", Immediate: true},
	{
		Name: CommandCompact, ArgumentHint: "[focus]", Description: "Compact the context",
		Arguments: true, ReadOnly: true,
	},
	{Name: CommandSchedules, Description: "List schedules", ReadOnly: true},
	{
		Name: CommandBudget, ArgumentHint: "<request>",
		Description: "Arm, inspect or clear a one-shot cost/wall-time checkpoint", Arguments: true,
	},
	{
		Name: CommandConfig, ArgumentHint: "<request>",
		Description: "Change the daemon configuration or MCP servers", Arguments: true,
	},
	{Name: CommandSkill, ArgumentHint: "<name> [args]", Description: "Use a session skill", Arguments: true},
	{Name: CommandHelp, Description: "Show commands and skills", ReadOnly: true},
}

// SessionCommand describes one slash command. Arguments-less commands match only exactly.
type SessionCommand struct {
	Name         string
	ArgumentHint string
	Description  string
	// Arguments allows text after the name, separated by a space.
	Arguments bool
	// ReadOnly answers without the model and without waking a stopped root.
	ReadOnly bool
	// Immediate acts when sent, ahead of the queue and mid-run.
	Immediate bool
}

// IsReadOnlyCommand reports whether content invokes a ReadOnly command.
func IsReadOnlyCommand(content string) bool {
	return matchCommand(content, func(c SessionCommand) bool { return c.ReadOnly })
}

// IsImmediateCommand reports whether content invokes an Immediate command.
func IsImmediateCommand(content string) bool {
	return matchCommand(content, func(c SessionCommand) bool { return c.Immediate })
}

func matchCommand(content string, keep func(SessionCommand) bool) bool {
	content = strings.TrimSpace(content)

	for _, command := range SessionCommands {
		if !keep(command) {
			continue
		}

		if content == command.Name || (command.Arguments && strings.HasPrefix(content, command.Name+" ")) {
			return true
		}
	}

	return false
}
