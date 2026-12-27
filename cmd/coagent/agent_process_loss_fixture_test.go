//go:build integration && linux

package main

import (
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func processConfigureKilledAgent(f *processFixture, script, blocked string, release, held chan struct{},
	once *sync.Once, cancelled *atomic.Bool,
) {
	f.provider.set(func(request processModelRequest) processModelReply {
		if request.marker() == "e2e:mcp" {
			return processMCPReply(request, script)
		}
		if request.marker() == "e2e:other" {
			once.Do(func() { close(held) })
			if !processHold(request.Context, release) {
				cancelled.Store(true)
			}
			return processModelReply{Text: "other-unaffected"}
		}
		if _, ok := request.result("background-one"); !ok {
			return processCall("background-one", "bash", map[string]any{"command": "sleep 100", "background": true})
		}
		if _, ok := request.result("blocked-one"); !ok {
			return processCall("blocked-one", "bash", map[string]any{"command": blocked})
		}
		return processModelReply{Text: "lost-turn-recovered"}
	})
}

func processAssertKilledAgentOutcome(t *testing.T, f *processFixture, id int64, path, backgroundID string) {
	t.Helper()
	value, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "once\n", string(value), "recovery repeated a destructive command")
	found := false
	for _, process := range f.processes(t, id) {
		if process.GetId() == backgroundID {
			found = true
			assert.Equal(t, "interrupted", process.GetState())
		}
	}
	assert.True(t, found, "advertised background record disappeared")
}
