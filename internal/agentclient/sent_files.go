package agentclient

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
)

const sentFilePartBytes = 1 << 20

// SentFileHasSecret streams bytes without retaining any server-side file state.
func (c *Client) SentFileHasSecret(ctx context.Context, sessionID int64, content []byte) (bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	stream, err := c.sentFiles.CheckSentFile(ctx)
	if err != nil {
		return false, restoreError(err)
	}

	for offset := 0; offset < len(content) || offset == 0; offset += sentFilePartBytes {
		end := min(offset+sentFilePartBytes, len(content))
		if err := stream.Send(&agentv1.CheckSentFileRequest{
			SessionId: sessionID,
			Content:   content[offset:end],
		}); err != nil {
			break
		}
	}

	response, err := stream.CloseAndReceive()
	if err != nil {
		return false, restoreError(err)
	}

	return response.GetContainsSecret(), nil
}
