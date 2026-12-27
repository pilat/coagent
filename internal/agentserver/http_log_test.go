package agentserver

import (
	"bytes"
	"os"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/logger"
)

func TestAgentHTTPServer_MasksItsErrorLog(t *testing.T) {
	var output bytes.Buffer
	logger.Init(logger.WithConsoleOutput(&output))
	logger.SetRedactedValues([]string{"test-key"})
	t.Cleanup(func() {
		logger.SetRedactedValues(nil)
		logger.Init(logger.WithConsoleOutput(os.Stderr))
	})
	server := newAgentHTTPServer(connect.NewServer())
	require.NotNil(t, server.ErrorLog)
	server.ErrorLog.Print("handler panic: test-key")
	assert.Contains(t, output.String(), "handler panic: [REDACTED]")
	assert.NotContains(t, output.String(), "test-key")
}
