package telegram

import (
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
)

func TestHarnessScenario_HelpWithoutASkillAgentKeepsItsCommands(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	h := newDelayedTelegramHarnessWithReads(
		t,
		sentFileModel,
		nil,
		func(service environment.Service) environment.Service {
			return &readStartEnvironment{
				Service: service,
				fail:    &fail,
			}
		},
	)
	id := createChatWork(t, h)
	chat := h.controller.(controllerapi.ChatFocusController)
	require.NoError(t, chat.SetChatFocus(t.Context(), strconv.FormatInt(harnessChatID, 10), id))
	manager := newChatTelegramManager(t, h)
	var commands strings.Builder
	commands.WriteString("<b>Commands:</b>")
	for _, command := range publishedCommands {
		commands.WriteString("\n  /" + command[tgKeyCommand] + " — " + escapeHTML(command[tgKeyDescription]))
	}
	for _, command := range []string{"/help", "/start"} {
		before := len(chatMessages(h))
		manager.processUpdate(t.Context(), chatTelegramUpdate(command))
		assert.Equal(t, []string{commands.String(), "No skills loaded."}, chatMessages(h)[before:])
	}
}
