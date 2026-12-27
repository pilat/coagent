//go:build linux

package builtin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/tool"
)

func TestBashTool_TimeoutKillsDescendants(t *testing.T) {
	bash, _ := newTestBashTool(t)
	marker := filepath.Join(t.TempDir(), "descendant-writes")
	command := "while true; do printf x >>" + quoteShell(marker) + "; sleep 0.02; done & wait"
	params, err := json.Marshal(bashParams{Command: command, Timeout: 1000})
	require.NoError(t, err)

	result, err := bash.Execute(tool.WithCallID(context.Background(), "call_test"), params)
	require.NoError(t, err)
	assert.Equal(t, true, result.Metadata[metaKeyTimedOut])

	before, err := os.Stat(marker)
	require.NoError(t, err)
	time.Sleep(150 * time.Millisecond)
	after, err := os.Stat(marker)
	require.NoError(t, err)
	assert.Equal(t, before.Size(), after.Size(), "descendant survived timeout")
}
