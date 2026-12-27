package processsupervisor

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestSupervisor_ProcessIDCountersAreShared(t *testing.T) {
	first := New("")
	second := New("")
	firstID := first.newProcessID()
	secondID := second.newProcessID()

	require.True(t, sessionwire.ValidProcessID(firstID))
	require.True(t, sessionwire.ValidProcessID(secondID))
	assert.NotEqual(t, strings.Split(firstID, "_")[2], strings.Split(secondID, "_")[2],
		"different supervisors must not reuse a process counter")
}
