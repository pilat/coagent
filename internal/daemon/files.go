package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionfile"
	"github.com/pilat/coagent/internal/sessionwire"
)

var errNotUploaded = errors.New("an app may name only files uploaded to this session's project with UploadFile")

// OutputFile reads the kept copy named by this session's own output row.
func (s *Service) OutputFile(
	ctx context.Context,
	id, outputID, offset int64,
	maxBytes int,
) (controllerapi.OutputFileContent, error) {
	file, err := s.store.OutputFile(ctx, id, outputID)
	if err != nil {
		return controllerapi.OutputFileContent{}, fmt.Errorf("output %d: %w", outputID, err)
	}

	if file == nil {
		return controllerapi.OutputFileContent{}, fmt.Errorf("output %d has no file", outputID)
	}

	content, err := readFromAgent(ctx, s, id, func(ctx context.Context, rootID int64) ([]byte, error) {
		return s.agents.server.ReadSentFile(ctx, rootID, *file, offset, maxBytes)
	})
	if errors.Is(err, sessionfile.ErrChanged) {
		return controllerapi.OutputFileContent{}, fmt.Errorf(
			"the sent file of output %d has changed on disk", outputID,
		)
	}

	if errors.Is(err, agentserver.ErrFileMissing) {
		return controllerapi.OutputFileContent{}, fmt.Errorf(
			"the sent file of output %d is no longer on disk", outputID,
		)
	}

	if err != nil {
		return controllerapi.OutputFileContent{}, fmt.Errorf("output %d: %w", outputID, err)
	}

	return controllerapi.OutputFileContent{
		Content:      content,
		OmittedBytes: file.Size - offset - int64(len(content)),
	}, nil
}

// SaveInputFile follows replacements so uploads and sends use the same project's directory.
func (s *Service) SaveInputFile(ctx context.Context, id int64, name string, content []byte) (string, error) {
	return s.saveInputFile(ctx, id, name, content, false)
}

// SaveInputFileForApp accepts uploads only to sessions an app can send to.
func (s *Service) SaveInputFileForApp(ctx context.Context, id int64, name string, content []byte) (string, error) {
	return s.saveInputFile(ctx, id, name, content, true)
}

func (s *Service) saveInputFile(ctx context.Context, id int64, name string, content []byte, app bool) (string, error) {
	root, err := (orchestratorHost{s: s}).sendTarget(ctx, id)
	if err != nil {
		return "", err
	}

	if app {
		if err := s.refuseAppProjectChat(ctx, root.ID); err != nil {
			return "", err
		}
	}

	return readFromAgent(ctx, s, root.ID, func(ctx context.Context, rootID int64) (string, error) {
		if app && rootID != root.ID {
			if err := s.refuseAppProjectChat(ctx, rootID); err != nil {
				return "", err
			}
		}

		return s.agents.server.SaveInputFile(ctx, rootID, root.ID, name, content)
	})
}

func (s *Service) requireInputNames(ctx context.Context, sessionID int64, paths []string) error {
	if len(paths) == 0 {
		return nil
	}

	root, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("load input-file project: %w", err)
	}

	for _, path := range paths {
		if !sessionfile.NamesInput(root.ProjectID, path) {
			return errNotUploaded
		}
	}

	return nil
}

func (s *Service) inputFiles(
	ctx context.Context,
	sessionID int64,
	paths []string,
	sender string,
	uploadedOnly bool,
) ([]sessionwire.File, string, error) {
	if len(paths) == 0 {
		return nil, "", nil
	}

	inspected, err := s.inspectFiles(ctx, sessionID, paths)
	if err != nil {
		return nil, "", fmt.Errorf("inspect input files: %w", err)
	}

	if uploadedOnly {
		for _, file := range inspected {
			if !file.Uploaded {
				return nil, "", errNotUploaded
			}
		}
	}

	files := make([]sessionwire.File, 0, len(inspected))
	for _, file := range inspected {
		if file.Refusal != "" {
			return nil, "", fmt.Errorf("inspect input files: %s", file.Refusal)
		}

		files = append(files, sessionwire.File{
			Path: file.Path,
			Size: file.Size,
		})
	}

	return files, sessionfile.Note(sender, inspected), nil
}

func (s *Service) inspectFiles(ctx context.Context, sessionID int64, paths []string) ([]sessionfile.Inspected, error) {
	return readFromAgent(ctx, s, sessionID, func(ctx context.Context, rootID int64) ([]sessionfile.Inspected, error) {
		return s.agents.server.InspectFiles(ctx, rootID, paths)
	})
}
