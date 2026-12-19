package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

const (
	memorySaveTitle = "Memory save"
)

var (
	_ tool.Tool           = (*memorySaveTool)(nil)
	_ tool.PromptDeclarer = (*memorySaveTool)(nil)
)

// memorySaveParams are the parameters for the memory_save tool.
type memorySaveParams struct {
	Text string `json:"text"`
}

type memorySaveTool struct {
	store     Memories
	sessionID int64
}

// NewMemorySaveTool binds memory writes to the calling session.
func NewMemorySaveTool(store Memories, sessionID int64) tool.Tool {
	return &memorySaveTool{
		store:     store,
		sessionID: sessionID,
	}
}

func (t *memorySaveTool) ID() string         { return "memory_save" }
func (t *memorySaveTool) ParallelSafe() bool { return false }

func (t *memorySaveTool) Description() string {
	return fmt.Sprintf(`Save a short per-project memory (max %d chars, max %d per project).

Use when the user asks you to remember something. Saved memories are loaded into new opening turns; the current session retains its opening snapshot.`, sessionwire.MemoryMaxTextLen, sessionwire.MemoryMaxCount)
}

func (t *memorySaveTool) PromptDeclaration() tool.PromptDeclaration {
	return tool.PromptDeclaration{Group: tool.PromptGroupMemory, Order: 1, Memory: true}
}

func (t *memorySaveTool) Parameters() json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{
		"type": "object",
		"properties": {
			"text": {
				"type": "string",
				"description": "The memory text to save (max %d characters).",
				"maxLength": %d
			}
		},
		"required": ["text"]
	}`, sessionwire.MemoryMaxTextLen, sessionwire.MemoryMaxTextLen))
}

func (t *memorySaveTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	var p memorySaveParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("invalid parameters: %w", err)
	}

	if p.Text == "" {
		return nil, errors.New("text is required")
	}

	if len(p.Text) > sessionwire.MemoryMaxTextLen {
		return &tool.Result{
			Title:  memorySaveTitle,
			Output: sessionwire.MemoryLengthRefusalText(len(p.Text)),
		}, nil
	}

	memories, err := t.store.ListMemories(ctx, t.sessionID)
	if err != nil {
		return nil, fmt.Errorf("count memories: %w", err)
	}

	count := len(memories)

	if count >= sessionwire.MemoryMaxCount {
		return &tool.Result{
			Title:  memorySaveTitle,
			Output: sessionwire.MemoryCountRefusalText(count),
		}, nil
	}

	id, err := t.store.SaveMemory(ctx, t.sessionID, p.Text)
	if err != nil {
		return nil, fmt.Errorf("save memory: %w", err)
	}

	return &tool.Result{
		Title:  memorySaveTitle,
		Output: fmt.Sprintf("Saved memory %d (%d/%d): %s", id, count+1, sessionwire.MemoryMaxCount, p.Text),
	}, nil
}
