//go:build integration && linux

package main

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type walkState struct {
	fixture  *processFixture
	provider *walkProvider
	a        int64
	b        int64
	c        int64
}

func TestHarnessE2E_OrdinaryUseInARealBox(t *testing.T) {
	began := time.Now()
	defer func() { t.Logf("ordinary-use walk elapsed: %s", time.Since(began)) }()
	walk := newWalkState(t)
	for _, step := range []struct {
		name string
		run  func(*testing.T)
	}{
		{name: "schedule", run: walk.schedule},
		{name: "skill", run: walk.skill},
		{name: "upload", run: walk.upload},
		{name: "sent file", run: walk.sentFile},
		{name: "package", run: walk.installPackage},
		{name: "second session shares the package", run: walk.sharedPackage},
		{name: "virtual key and refused address", run: walk.virtualKey},
		{name: "boxes and secrets", run: walk.boxesAndSecrets},
		{name: "subagent", run: walk.subagent},
		{name: "MCP server", run: walk.mcp},
		{name: "command and AI blocks", run: walk.pipeline},
		{name: "stop", run: walk.stop},
		{name: "clear", run: walk.clear},
		{name: "background process and server restart", run: walk.restart},
		{name: "schedule tick", run: walk.awaitTick},
		{name: "kill", run: walk.kill},
	} {
		if !t.Run(step.name, step.run) {
			return
		}
	}
	require.False(t, walk.provider.leakedValue(), "the real value reached a provider request")
}

func newWalkState(t *testing.T) *walkState {
	t.Helper()
	f := newRealBoxFixture(t)
	value := strings.Repeat("walk-example-", 4)
	walkPrepare(t, f, value)
	provider := &walkProvider{project: f.project, value: value, requests: make(map[string][]byte)}
	f.provider.mu.Lock()
	f.provider.observe = provider.observe
	f.provider.mu.Unlock()
	f.provider.set(provider.reply)
	f.start(t)

	return &walkState{fixture: f, provider: provider}
}
