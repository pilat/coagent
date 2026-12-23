package environment

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestAgentOutput_MasksAndCutsLines(t *testing.T) {
	var logs bytes.Buffer
	logger.Init(logger.WithConsoleOutput(&logs))
	logger.SetRedactedValues([]string{"test-key"})
	t.Cleanup(func() {
		logger.SetRedactedValues(nil)
		logger.Init(logger.WithConsoleOutput(os.Stderr))
	})

	output := newAgentOutput(7, "test-token")
	_, err := output.Write([]byte("split test-"))
	require.NoError(t, err)
	_, err = output.Write([]byte("key and test-token\n"))
	require.NoError(t, err)
	_, err = output.Write([]byte(strings.Repeat("x", logger.MaxRelayLineBytes-3) + "test-key"))
	require.NoError(t, err)
	_, err = output.Write([]byte(strings.Repeat("y", logger.MaxRelayLineBytes) + "\nlast test-key"))
	require.NoError(t, err)
	output.finish()

	lines := strings.Split(strings.TrimSuffix(logs.String(), "\n"), "\n")
	require.Len(t, lines, 3)
	assert.Equal(t, "agent of project 7 | split [REDACTED] and [REDACTED]", lines[0])
	assert.NotContains(t, lines[1], "tes", "the secret's prefix must not survive the artificial cutoff")
	for _, line := range lines {
		assert.LessOrEqual(t, len(strings.TrimPrefix(line, "agent of project 7 | ")), logger.MaxRelayLineBytes)
	}
	assert.Equal(t, "agent of project 7 | last [REDACTED]", lines[2])
	assert.Equal(t, "last [REDACTED]", output.last)
	assert.NotContains(t, logs.String(), "test-key")
	assert.NotContains(t, logs.String(), "test-token")
}

func TestAgentProcess_RequiresASandboxDecision(t *testing.T) {
	a := New(nil).StartAgent(sessionwire.Tree{}, "test-key")
	<-a.Done()
	require.ErrorContains(t, a.Err(), "tree sandbox is required")
	assert.False(t, a.Stale())
}
