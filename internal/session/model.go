package session

import (
	"context"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionevent"
)

// Model accepts an assembled request without exposing provider credentials.
type Model interface {
	Chat(context.Context, llmwire.Request) (*llmwire.Response, error)
}

// ModelFacts describes the model choice the server gave this session.
type ModelFacts struct {
	ID              string
	Effort          string
	ContextWindow   int
	InputModalities []string
	NativeSearch    bool
	PromptSection   string
}

// SwitchModel queues the facts for adoption at the next model step.
func (s *Session) SwitchModel(facts ModelFacts) {
	s.modelMu.Lock()
	defer s.modelMu.Unlock()

	s.pendingModel = &facts
}

func (s *Session) applyModelSwitch() {
	s.modelMu.Lock()
	if s.pendingModel == nil {
		s.modelMu.Unlock()

		return
	}

	s.modelFacts = *s.pendingModel
	s.pendingModel = nil
	s.baseline = nil
	s.modelEpoch++
	s.prompt.SetModelsSection(s.modelFacts.PromptSection)
	s.prompt.SetModelSearch(s.registry, s.modelFacts.NativeSearch)
	s.modelMu.Unlock()

	s.emit(sessionevent.Notification{Type: sessionevent.NotifyContextChanged})
}

func (s *Session) contextWindow() int {
	s.modelMu.RLock()
	defer s.modelMu.RUnlock()

	if s.modelFacts.ContextWindow > 0 {
		return s.modelFacts.ContextWindow
	}

	return compactionThreshold
}

func (s *Session) chat(
	ctx context.Context,
	system string,
	messages []llmwire.Message,
	tools []llmwire.ToolSchema,
	opts ...llmwire.ChatOption,
) (*llmwire.Response, error) {
	s.modelMu.RLock()
	facts := s.modelFacts
	s.modelMu.RUnlock()

	options := llmwire.ApplyChatOptions(opts)

	if !facts.NativeSearch {
		options.NativeSearchOff = true
	}

	request := llmwire.Request{
		Model:    facts.ID,
		Effort:   facts.Effort,
		System:   system,
		Messages: s.withImages(ctx, messages, facts.InputModalities),
		Tools:    tools,
		Options:  options,
	}

	//nolint:wrapcheck // wrapped at the two operation-level callers
	return s.model.Chat(ctx, request)
}
