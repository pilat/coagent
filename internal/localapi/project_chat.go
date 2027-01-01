package localapi

import (
	"context"
	"path/filepath"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/v1"
)

func (sessionService) OpenProjectChat(
	ctx context.Context, req *coagentv1.OpenProjectChatRequest,
) (*coagentv1.OpenProjectChatResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if !filepath.IsAbs(req.GetWorkDir()) {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "work_dir must be an absolute path")
	}

	id, err := author.control.OpenProjectChat(ctx, req.GetWorkDir())
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.OpenProjectChatResponse{SessionId: id}, nil
}
