package localapi

import (
	"context"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

func (sessionService) UploadFile(
	ctx context.Context,
	req *coagentv1.UploadFileRequest,
) (*coagentv1.UploadFileResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if req.GetSessionId() <= 0 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "session_id must be positive")
	}

	if len(req.GetContent()) == 0 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "content must not be empty")
	}

	path, err := author.control.UploadFile(ctx, req.GetSessionId(), req.GetName(), req.GetContent())
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.UploadFileResponse{Path: path}, nil
}

func fileInfo(file controllerapi.FileInfo) *coagentv1.File {
	return &coagentv1.File{Path: file.Path, SizeBytes: file.Size}
}
