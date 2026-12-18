package daemon

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llm"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

type stoppedModelCall struct {
	scriptedLLM
	started chan struct{}
	ended   chan struct{}
	calls   atomic.Int32
	answer  atomic.Bool
}

func TestScenario_StopDuringAModelCallEndsTheProviderRequest(t *testing.T) {
	provider := &stoppedModelCall{started: make(chan struct{}), ended: make(chan struct{})}
	h := newHarness(t, harnessOptions{
		clientFor: func(*config.Config) (llm.Client, error) { return provider, nil },
	})
	root := h.send("start work", nil)
	waitForScenarioSignal(t, provider.started, "provider request started")
	h.say(root, "/stop")
	waitForScenarioSignal(t, provider.ended, "provider request ended")
	require.Equal(t, sessionwire.SessionStatusStopped, h.session(root).Status)
	assert.EqualValues(t, 1, provider.calls.Load())
	assert.Equal(t, 1, h.countOutbox(root, func(text string) bool { return text == "⏳ Stopping…" }))
	assert.Equal(t, 1, h.countOutbox(root, func(text string) bool {
		return text == "⏸️ Session stopped\nCancelled background processes: 0"
	}))
	assert.Zero(t, h.countOutbox(root, func(text string) bool {
		return strings.Contains(text, "LLM error") || strings.Contains(text, "Session error")
	}))
	provider.answer.Store(true)
	h.reply(root, "later input", "later answer")
}

func TestScenario_ModelSwitchDuringCompactionFinishesItOnTheOldModel(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	defer closeOnce(release)
	var mu sync.Mutex
	var summaries, later []string
	h := newHarness(t, harnessOptions{
		configure: withKnownModels([]string{"fake-model", "other-model"}),
		observeRequest: func(request providerRequest) {
			mu.Lock()
			defer mu.Unlock()
			if modelRequestContains(request, "continuation checkpoint") ||
				modelRequestContains(request, "TOOLS ARE UNAVAILABLE") {
				summaries = append(summaries, request.Model)
			} else if modelRequestContains(request, "later input") {
				later = append(later, request.Model)
			}
		},
		respond: func(system string, messages []llmwire.Message) *llmwire.Response {
			if isCompactionInstruction(messages) {
				close(started)
				<-release
				return callReply("summary-tool", "ls", `{"path":"."}`)
			}
			if len(messages) > 0 && strings.Contains(messages[len(messages)-1].Content, "TOOLS ARE UNAVAILABLE") {
				return textReply("## Goal\nsome work\n## Progress\n- done\n## Context for Continuation\ncarry on")
			}
			if hasUserContaining(messages, "later input") {
				return textReply("later answer")
			}
			return compactOnlyRespond(system, messages)
		},
	})
	collector := h.collect()
	root := h.ask("do some work", "work done")
	h.say(root, "/compact")
	waitForScenarioSignal(t, started, "summarizer request started")
	require.NoError(t, h.mgr.SetModel(h.ctx, root, "other-model", ""))
	close(release)
	collector.waitMessage(root, noticeCompacted)
	h.waitAnswer(root, "")
	mu.Lock()
	assert.Equal(t, []string{"fake-model", "fake-model"}, summaries)
	mu.Unlock()
	assert.Equal(t, []string{noticeCompacting, noticeCompacted}, compactionNotices(collector.snapshot(), root))
	assert.Equal(t, "other-model", h.session(root).Model)
	h.reply(root, "later input", "later answer")
	mu.Lock()
	assert.NotEmpty(t, later)
	for _, model := range later {
		assert.Equal(t, "other-model", model)
	}
	mu.Unlock()
}

func (c *stoppedModelCall) Chat(
	ctx context.Context,
	_ string,
	_ []llmwire.Message,
	_ []llmwire.ToolSchema,
	_ ...llmwire.ChatOption,
) (*llmwire.Response, error) {
	c.calls.Add(1)
	if c.answer.Load() {
		return textReply("later answer"), nil
	}
	close(c.started)
	<-ctx.Done()
	close(c.ended)
	return nil, ctx.Err()
}

func modelRequestContains(request providerRequest, text string) bool {
	for _, message := range request.Messages {
		if message.Role == llmwire.RoleSystem {
			continue
		}
		var content string
		if err := json.Unmarshal(message.Content, &content); err == nil && strings.Contains(content, text) {
			return true
		}
	}
	return false
}
