//go:build integration && linux

package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
)

func TestWalk_ProcessEnvironmentControl(t *testing.T) {
	prefix := "WALK_TOKEN=coagent-virtual-"
	marker := "walk-process-environments:"
	for _, test := range []struct {
		name, output string
		want         bool
	}{
		{name: "missing marker", output: prefix},
		{name: "only plain env", output: prefix + "\n" + marker + "\nother"},
		{name: "proc env", output: "env\n" + marker + "\n" + prefix, want: true},
		{name: "command marker", output: marker + prefix + marker + "other"},
	} {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, strings.Contains(walkProcessEnvironment(test.output), prefix))
			encoded, err := json.Marshal(test.output)
			require.NoError(t, err)
			assert.Equal(t, test.want, strings.Contains(walkProcessEnvironment(string(encoded)), prefix))
		})
	}
}

func TestWalk_ClosingRowLetsTicksPass(t *testing.T) {
	rows := []*coagentv1.OutputRow{
		{Id: 1, Type: coagentv1.OutputType_OUTPUT_TYPE_MESSAGE, Content: "Schedule tick #1"},
		{Id: 2, Type: coagentv1.OutputType_OUTPUT_TYPE_SESSION_CLOSED},
	}
	calls := 0
	closed := walkClosedOutput(func() *coagentv1.OutputRow {
		require.Less(t, calls, len(rows))
		row := rows[calls]
		calls++
		return row
	})
	assert.Equal(t, int64(2), closed.GetId())
	assert.Equal(t, 2, calls)
}
