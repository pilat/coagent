package localapi

import (
	"context"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/v1"
)

const maxBlockOutputBytes = 256 * 1024

// GetBlockOutput returns a bounded tail of a command's combined streams with registered secrets masked.
func (pipelineService) GetBlockOutput(
	ctx context.Context, req *coagentv1.GetBlockOutputRequest,
) (*coagentv1.GetBlockOutputResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if req.GetMaxBytes() < 1 || req.GetMaxBytes() > maxBlockOutputBytes {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "max_bytes must be 1-%d", maxBlockOutputBytes)
	}

	output, err := author.control.BlockOutput(ctx, req.GetExecutionId(), int(req.GetMaxBytes()))
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.GetBlockOutputResponse{Output: output.Content, OmittedBytes: output.OmittedBytes}, nil
}
