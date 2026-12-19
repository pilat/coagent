package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/pilat/coagent/internal/tool"
)

var (
	_ tool.Tool           = (*memoryDeleteTool)(nil)
	_ tool.PromptDeclarer = (*memoryDeleteTool)(nil)
)

// memoryDeleteParams are the parameters for the memory_delete tool.
type memoryDeleteParams struct {
	ID int64 `json:"id"`
}

type memoryDeleteTool struct {
	store     Memories
	sessionID int64
}

// NewMemoryDeleteTool binds memory deletion to the calling session.
func NewMemoryDeleteTool(store Memories, sessionID int64) tool.Tool {
	return &memoryDeleteTool{
		store:     store,
		sessionID: sessionID,
	}
}

func (t *memoryDeleteTool) ID() string         { return "memory_delete" }
func (t *memoryDeleteTool) ParallelSafe() bool { return false }

func (t *memoryDeleteTool) Description() string {
	return `Delete a curated memory by ID.

Use when a memory is outdated or needs to be replaced. The change is loaded into new opening turns; the current session retains its opening snapshot.`
}

func (t *memoryDeleteTool) PromptDeclaration() tool.PromptDeclaration {
	return tool.PromptDeclaration{Group: tool.PromptGroupMemory, Order: 2, Memory: true}
}

func (t *memoryDeleteTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"id": {
				"type": "integer",
				"description": "The memory ID to delete."
			}
		},
		"required": ["id"]
	}`)
}

func (t *memoryDeleteTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	var p memoryDeleteParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("invalid parameters: %w", err)
	}

	if p.ID == 0 {
		return nil, errors.New("id is required")
	}

	if err := t.store.DeleteMemory(ctx, t.sessionID, p.ID); err != nil {
		return nil, fmt.Errorf("delete memory: %w", err)
	}

	// Show remaining memories
	remaining, err := t.store.ListMemories(ctx, t.sessionID)
	if err != nil {
		return &tool.Result{
			Title:  "Memory delete",
			Output: fmt.Sprintf("Deleted memory %d. (Could not list remaining: %v)", p.ID, err),
		}, nil
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Deleted memory %d. Remaining memories (%d):\n", p.ID, len(remaining))

	for _, m := range remaining {
		fmt.Fprintf(&sb, "- [%d] %s\n", m.ID, m.Text)
	}

	if len(remaining) == 0 {
		sb.WriteString("(none)")
	}

	return &tool.Result{
		Title:  "Memory delete",
		Output: sb.String(),
	}, nil
}
