package daemon

import (
	"context"
	"fmt"
	"io"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
)

func TestHarnessScenario_TheChatReadsOnlyTheCurrentGroupRound(t *testing.T) {
	prepare := newHeldCommand()
	var lists atomic.Int32
	h := newHarness(t, harnessOptions{respond: trivialRespond, runCommand: func(
		ctx context.Context, command environment.Command, stdout, stderr io.Writer,
	) (int, error) {
		item := command.Environment["COAGENT_ITEM"]
		switch command.Script {
		case "list":
			if lists.Add(1) == 1 {
				_, _ = fmt.Fprintln(stdout, "first\nsecond")
			} else {
				_, _ = fmt.Fprintln(stdout, "third\nfourth")
			}
		case "prepare":
			if item == "third" {
				return prepare.run(ctx, command, stdout, stderr)
			}
		case "lint":
			_, _ = fmt.Fprintln(stdout, "checked "+item)
		}
		return 0, nil
	}})
	definition := scenarioGroup(bashBlock("Lint", "lint"))
	group := definition.Blocks[0].Group
	group.ForEach.List = "{{List}}"
	group.Blocks = append(group.Blocks, bashBlock("Prepare", "prepare"))
	group.Connections = []controllerapi.Connection{after("", "Prepare"), after("Prepare", "Lint")}
	definition.Blocks = append(definition.Blocks, bashBlock("List", "list"))
	definition.Connections = []controllerapi.Connection{
		after("", "List"), after("List", "Each"), {From: "Each", To: "List", Limit: 1},
	}
	h.savePipeline(definition)
	chat, host := h.openProjectChat(), h.projectChat()
	id := h.chatRun(chat, "Test", nil)
	waitForScenarioSignal(t, prepare.started, "the current group's first item")
	assert.Equal(t, []string{"third", "fourth"}, h.execution(id, "Each").Items)
	for _, selection := range []int{2, 0} {
		_, err := host.ReadRun(h.ctx, chat, id, "Lint", selection)
		assert.EqualError(t, err, fmt.Sprintf(`run #%d has not come to a block "Lint"`, id), "item %d", selection)
	}
}
