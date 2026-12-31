package environment

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunCommand_StopsTheBoxAnEarlierServerLeft(t *testing.T) {
	f := newBoxFixture(t)
	f.enter(t)
	next := New(nil, nil)
	var output bytes.Buffer
	status, err := next.RunCommand(t.Context(), f.tree(), commandToken(),
		Command{Program: "bash", Script: "printf carried"}, &output, &output)
	require.NoError(t, err)
	assert.Equal(t, 0, status)
	assert.Equal(t, "carried", output.String())
	calls, err := os.ReadFile(filepath.Join(f.state, "calls"))
	require.NoError(t, err)
	require.Contains(t, string(calls), `"stop"`)
	require.Contains(t, string(calls), CommandMode)
	assert.Less(t, strings.Index(string(calls), `"stop"`), strings.Index(string(calls), CommandMode))
}
