package agentserver

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionfile"
	"github.com/pilat/coagent/internal/sessionwire"
)

const filePartBytes = 1 << 20

// ProcessOutput keeps a captured tail and its omitted prefix together across the read boundary.
type ProcessOutput struct {
	Content      []byte
	OmittedBytes int64
}

// ReadSentFile serves only the part of the kept copy named by the server's row.
func (s *Server) ReadSentFile(ctx context.Context, rootID int64,
	file sessionwire.File, offset int64, maxBytes int,
) ([]byte, error) {
	part, err := s.readFile(ctx, rootID, &agentv1.ReadFile{
		File: &agentv1.ReadFile_SentFile{SentFile: &agentv1.SentFile{
			Path:      file.Path,
			SizeBytes: file.Size,
		}},
		Offset:   offset,
		MaxBytes: int64(min(maxBytes, filePartBytes)),
	})
	if err != nil {
		return nil, err
	}

	return part.GetContent(), nil
}

// ReadProcessOutput fixes the tail's end at the first answer while a process keeps writing.
func (s *Server) ReadProcessOutput(ctx context.Context, rootID int64,
	path string, maxBytes int64,
) (ProcessOutput, error) {
	part, err := s.readFile(ctx, rootID, &agentv1.ReadFile{
		File:     &agentv1.ReadFile_ProcessOutputPath{ProcessOutputPath: path},
		Offset:   -maxBytes,
		MaxBytes: min(maxBytes, filePartBytes),
	})
	if err != nil {
		return ProcessOutput{}, err
	}

	start := part.GetOffset()
	end := part.GetSizeBytes()
	content := part.GetContent()
	offset := start + int64(len(content))

	for offset < end {
		part, err = s.readFile(ctx, rootID, &agentv1.ReadFile{
			File:     &agentv1.ReadFile_ProcessOutputPath{ProcessOutputPath: path},
			Offset:   offset,
			MaxBytes: min(end-offset, filePartBytes),
		})
		if err != nil {
			return ProcessOutput{}, err
		}

		if part.GetSizeBytes() < end {
			return ProcessOutput{}, errors.New("the captured output shrank during its read")
		}

		content = append(content, part.GetContent()...)
		offset += int64(len(part.GetContent()))
	}

	return ProcessOutput{
		Content:      content,
		OmittedBytes: start,
	}, nil
}

// SaveInputFile sends ordered bounded parts so uploads need no server filesystem access.
func (s *Server) SaveInputFile(ctx context.Context, rootID, sessionID int64,
	name string, content []byte,
) (string, error) {
	var path string

	for offset := 0; offset == 0 || offset < len(content); offset += filePartBytes {
		end := min(offset+filePartBytes, len(content))

		answer, err := s.readAnswer(ctx, rootID, &agentv1.AttachResponse{
			Message: &agentv1.AttachResponse_PutFile{PutFile: &agentv1.PutFile{
				SessionId: sessionID,
				Name:      name,
				Path:      path,
				Offset:    int64(offset),
				Content:   content[offset:end],
			}},
		}, uploadTimeout, errAnswerOverdue)
		if err != nil {
			return "", err
		}

		if answer.GetPath() == "" || (path != "" && answer.GetPath() != path) {
			return "", errors.New("the session's agent returned a different upload path")
		}

		path = answer.GetPath()
	}

	return path, nil
}

// InspectFiles keeps path authority and ordering on the server when accepting metadata.
func (s *Server) InspectFiles(ctx context.Context, rootID int64, paths []string) ([]sessionfile.Inspected, error) {
	answer, err := s.readAnswer(ctx, rootID, &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_InspectFiles{InspectFiles: &agentv1.InspectFiles{Paths: paths}},
	}, readTimeout, errAnswerOverdue)
	if err != nil {
		return nil, err
	}

	inspected := answer.GetFiles()
	if len(inspected) != len(paths) {
		return nil, fmt.Errorf("the session's agent inspected %d files, want %d", len(inspected), len(paths))
	}

	files := make([]sessionfile.Inspected, len(paths))
	for index, path := range paths {
		file := inspected[index]
		files[index] = sessionfile.Inspected{
			Path:     path,
			Size:     file.GetSizeBytes(),
			Image:    file.GetImage(),
			Uploaded: file.GetUploaded(),
			Refusal:  file.GetRefusal(),
		}
	}

	return files, nil
}

func (s *Server) readFile(ctx context.Context, rootID int64, request *agentv1.ReadFile) (*agentv1.FileContent, error) {
	answer, err := s.readAnswer(ctx, rootID, &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_ReadFile{ReadFile: request},
	}, readTimeout, errAnswerOverdue)
	if err != nil {
		return nil, err
	}

	part := answer.GetFile()

	state := part.GetState()
	if state == agentv1.FileState_FILE_STATE_MISSING {
		return nil, ErrFileMissing
	}

	if state == agentv1.FileState_FILE_STATE_CHANGED {
		return nil, sessionfile.ErrChanged
	}

	if state != agentv1.FileState_FILE_STATE_READ {
		return nil, errors.New("the session's agent returned no file state")
	}

	offset := request.GetOffset()
	if offset < 0 {
		offset = max(part.GetSizeBytes()+offset, 0)
	}

	if part.GetOffset() < 0 || part.GetOffset() != offset || part.GetSizeBytes() < offset ||
		int64(len(part.GetContent())) > request.GetMaxBytes() ||
		int64(len(part.GetContent())) > part.GetSizeBytes()-offset ||
		(len(part.GetContent()) == 0 && offset < part.GetSizeBytes() && request.GetMaxBytes() > 0) {
		return nil, errors.New("the session's agent returned an invalid file part")
	}

	if file := request.GetSentFile(); file != nil && file.GetSizeBytes() != part.GetSizeBytes() {
		return nil, errors.New("the session's agent returned a different sent file size")
	}

	return part, nil
}
