package controllerapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// commandClass is how the daemon treats a session input: answered without the model, acted on when sent
// ahead of the queue, both, or queued for the model as ordinary text.
type commandClass struct {
	readOnly, immediate bool
}

var (
	toModel     = commandClass{}
	readOnly    = commandClass{readOnly: true}
	immediate   = commandClass{immediate: true}
	readOnlyNow = commandClass{readOnly: true, immediate: true}
)

func TestSessionCommands_ClassifyEveryInputByTheTable(t *testing.T) {
	for _, tt := range []struct {
		input string
		want  commandClass
	}{
		{"/status", readOnlyNow},
		{"  /status\n", readOnlyNow},
		{"/status now", toModel},
		{"/help", readOnly},
		{"/help me", toModel},
		{"/schedules", readOnly},
		{"/schedules all", toModel},
		{"/compact", readOnly},
		{"/compact keep the API notes", readOnly},
		{"/compactly", toModel},
		{"/stop", immediate},
		{"/stop now", toModel},
		{"/clear", immediate},
		{"/clear all", toModel},
		{"/kill", immediate},
		{"/budget", toModel},
		{"/budget $5 for 1h", toModel},
		{"/config add the github MCP server", toModel},
		{"/skill review the diff", toModel},
		{"/gwt feature", toModel},
		{"/foo", toModel},
		{"/STATUS", toModel},
		{"status", toModel},
		{"", toModel},
	} {
		got := commandClass{readOnly: IsReadOnlyCommand(tt.input), immediate: IsImmediateCommand(tt.input)}
		assert.Equal(t, tt.want, got, "%q", tt.input)
	}
}

// The flags drive dispatch, boot recovery, /help and ListCommands at once, so each one is pinned here.
func TestSessionCommands_TablePinsEachCommand(t *testing.T) {
	type flags struct {
		hint                           string
		arguments, readOnly, immediate bool
	}
	want := []struct {
		name string
		flags
	}{
		{CommandStatus, flags{readOnly: true, immediate: true}},
		{CommandStop, flags{immediate: true}},
		{CommandClear, flags{immediate: true}},
		{CommandKill, flags{immediate: true}},
		{CommandCompact, flags{hint: "[focus]", arguments: true, readOnly: true}},
		{CommandSchedules, flags{readOnly: true}},
		{CommandBudget, flags{hint: "<request>", arguments: true}},
		{CommandConfig, flags{hint: "<request>", arguments: true}},
		{CommandSkill, flags{hint: "<name> [args]", arguments: true}},
		{CommandHelp, flags{readOnly: true}},
	}
	if !assert.Len(t, SessionCommands, len(want)) {
		return
	}
	for i, command := range SessionCommands {
		assert.Equal(t, want[i].name, command.Name, "display order")
		got := flags{
			hint: command.ArgumentHint, arguments: command.Arguments,
			readOnly: command.ReadOnly, immediate: command.Immediate,
		}
		assert.Equal(t, want[i].flags, got, command.Name)
		assert.NotEmpty(t, command.Description, command.Name)
		assert.NotContainsf(t, command.Name, "'", "%s must stay safe to inline into SQL", command.Name)
		assert.NotContainsf(t, command.Name, "*", "%s must stay safe to inline into a GLOB", command.Name)
	}
}
