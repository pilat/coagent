package sessionwire

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestInboxHeldAnswer_OnlySnapshotsOfHandledCommands(t *testing.T) {
	for _, test := range []struct {
		command string
		key     string
		held    bool
	}{
		{command: StatusCommand, key: InputAttributeStatus, held: true},
		{command: SchedulesCommand, key: InputAttributeSchedules, held: true},
		{command: HelpCommand, key: "help"},
		{command: CompactCommand, key: "compact"},
		{command: "/skill", key: "skill"},
	} {
		for _, answer := range []string{"", "stored answer"} {
			t.Run(test.command+"/"+answer, func(t *testing.T) {
				input := InboxInput{
					Source:     InputSourceSchedule,
					RawContent: test.command,
					Attributes: map[string]any{test.key: answer},
				}
				got, held := input.HeldAnswer()
				assert.Equal(t, answer, got)
				assert.Equal(t, test.held, held)
			})
		}
	}
}
