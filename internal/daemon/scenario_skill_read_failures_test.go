package daemon

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	coagentv1 "github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

type failedSkillSources struct {
	agent.Server
}

func TestScenario_AFailedSkillReadKeepsTheBuiltInCommands(t *testing.T) {
	h := operatorReadHarness(t, harnessOptions{})
	root := h.createRoot(nil)
	h.mgr.environments = refusedReadEnvironment{
		Service: h.mgr.environments,
		cause:   errors.New("skill agent cannot start"),
	}
	client := operatorReadDiscovery(t, h)
	commands, err := client.ListCommands(t.Context(), &coagentv1.ListCommandsRequest{SessionId: root})
	require.NoError(t, err)
	var names []string
	for _, command := range commands.GetCommands() {
		names = append(names, command.GetText())
	}
	var expected []string
	for _, command := range controllerapi.SessionCommands {
		expected = append(expected, command.Name)
	}
	assert.Equal(t, expected, names)
	assert.Empty(t, commands.GetSkills())
	skills, err := client.ListSkills(t.Context(), &coagentv1.ListSkillsRequest{SessionId: root})
	require.NoError(t, err)
	assert.Empty(t, skills.GetSkills())
}

func TestSkills_AFallbackLogsOneWarningWithItsCause(t *testing.T) {
	for _, kind := range []string{"cannot start", "closing", "agent error"} {
		t.Run(kind, func(t *testing.T) {
			h := operatorReadHarness(t, harnessOptions{})
			root := h.createRoot(nil)
			cause := failSkillRead(t, h, kind)
			core, logs := observer.New(zap.WarnLevel)
			ctx := logger.ToContext(t.Context(), zap.New(core))
			skills, err := h.mgr.Skills(ctx, root)
			require.NoError(t, err)
			assert.Empty(t, skills)
			warnings := logs.All()
			require.Len(t, warnings, 1)
			assert.Equal(t, "daemon.skills", warnings[0].LoggerName)
			assert.Equal(t, root, warnings[0].ContextMap()["session_id"])
			assert.Equal(t, cause, warnings[0].ContextMap()["error"])
		})
	}
}

// LoadSources forces a valid agent to return an explicit listing error.
func (s failedSkillSources) LoadSources(ctx context.Context, sessionID int64) (sessionwire.Sources, error) {
	return sessionwire.Sources{}, errors.New("skill sources unavailable")
}

func failSkillRead(t *testing.T, h *harness, kind string) string {
	t.Helper()
	switch kind {
	case "cannot start":
		h.mgr.environments = refusedReadEnvironment{
			Service: h.mgr.environments,
			cause:   errors.New("skill agent cannot start"),
		}
		return "start the session's agent: skill agent cannot start"
	case "closing":
		h.mgr.life.close()
		return controllerapi.ErrUnavailable.Error()
	default:
		h.decorateAgent = func(server agent.Server) agent.Server { return failedSkillSources{Server: server} }
		return "load skill sources: skill sources unavailable"
	}
}
