package agentclient

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

// SaveMemory lets the server derive the project from the calling session.
func (c *Client) SaveMemory(ctx context.Context, sessionID int64, text string) (int64, error) {
	response, err := c.memories.SaveMemory(ctx, &agentv1.SaveMemoryRequest{
		SessionId: sessionID,
		Text:      text,
	})

	return response.GetMemoryId(), restoreError(err)
}

// DeleteMemory cannot choose a project independently of the calling session.
func (c *Client) DeleteMemory(ctx context.Context, sessionID, memoryID int64) error {
	_, err := c.memories.DeleteMemory(ctx, &agentv1.DeleteMemoryRequest{
		SessionId: sessionID,
		MemoryId:  memoryID,
	})

	return restoreError(err)
}

// ListMemories reads curated entries in the calling session's project.
func (c *Client) ListMemories(ctx context.Context, sessionID int64) ([]sessionwire.Memory, error) {
	response, err := c.memories.ListMemories(ctx, &agentv1.ListMemoriesRequest{SessionId: sessionID})
	if err != nil {
		return nil, restoreError(err)
	}

	var memories []sessionwire.Memory

	for _, memory := range response.GetMemories() {
		memories = append(memories, sessionwire.Memory{
			ID:   memory.GetId(),
			Text: memory.GetText(),
		})
	}

	return memories, nil
}
