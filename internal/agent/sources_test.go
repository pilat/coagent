package agent

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestAgent_LoadsSourcesForEveryRun(t *testing.T) {
	server, build := newScriptedServer(t)
	server.opening.Record.AgentType = "general"
	calls := 0
	server.onSources = func(_ context.Context, id int64) (sessionwire.Sources, error) {
		assert.Equal(t, int64(1), id)
		calls++
		if calls == 3 {
			return sessionwire.Sources{}, errors.New("fixture sources unavailable")
		}

		return sessionwire.Sources{Skills: []sessionwire.SourceFile{
			{
				Name: "run-guide",
				Path: "/fixture/run-guide/SKILL.md",
				Content: fmt.Appendf(
					nil,
					"---\nname: run-guide\ndescription: source generation %d\n---\nGuide body.",
					calls,
				),
			},
		}}, nil
	}
	requests := make(chan llmwire.Request, 2)
	server.onChat = func(_ context.Context, request llmwire.Request) (*llmwire.Response, error) {
		requests <- request
		return nil, context.Canceled
	}
	agent := New(server, build)
	cancel, done := startAgent(t, agent)
	for generation := range 2 {
		server.controls <- activateMessage(1)
		request := receive(t, requests)
		assert.Contains(t, request.System, fmt.Sprintf("source generation %d", generation+1))
		report := receive(t, server.ends)
		require.Empty(t, report.report.OpenError)
	}
	server.controls <- activateMessage(1)
	report := receive(t, server.ends)
	assert.Equal(t, sessionwire.AssemblyErrorText("load sources: fixture sources unavailable"), report.report.OpenError)
	cancel()
	receive(t, done)
	assert.Equal(t, 3, calls)
}
