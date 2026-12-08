package localapi

import (
	"context"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

func (outputService) GetOutputFile(
	ctx context.Context,
	req *coagentv1.GetOutputFileRequest,
) (*coagentv1.GetOutputFileResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	switch {
	case req.GetOutputId() <= 0:
		return nil, connect.Errorf(connect.CodeInvalidArgument, "output_id must be positive")
	case req.GetOffset() < 0:
		return nil, connect.Errorf(connect.CodeInvalidArgument, "offset must not be negative")
	case req.GetMaxBytes() < 1 || req.GetMaxBytes() > controllerapi.MaxOutputFileBytes:
		return nil, connect.Errorf(
			connect.CodeInvalidArgument,
			"max_bytes must be between 1 and %d",
			controllerapi.MaxOutputFileBytes,
		)
	}

	file, err := author.chat.OutputFile(
		ctx,
		req.GetSessionId(),
		req.GetOutputId(),
		req.GetOffset(),
		int(req.GetMaxBytes()),
	)
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.GetOutputFileResponse{Content: file.Content, OmittedBytes: file.OmittedBytes}, nil
}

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
