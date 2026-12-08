package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/sessionfile"
	"github.com/pilat/coagent/internal/sessionstore"
)

// SaveInputFile follows replacements so uploads and sends use the same project's directory.
func (s *Service) SaveInputFile(ctx context.Context, id int64, name string, content []byte) (string, error) {
	root, err := (orchestratorHost{s: s}).sendTarget(ctx, id)
	if err != nil {
		return "", err
	}

	file, err := sessionfile.SaveInput(root.ProjectID, root.ID, name, content)
	if err != nil {
		return "", fmt.Errorf("save input file: %w", err)
	}

	return file.Path, nil
}

func (s *Service) requireUploaded(ctx context.Context, sessionID int64, paths []string) error {
	if len(paths) == 0 {
		return nil
	}

	root, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("load input-file project: %w", err)
	}

	for _, path := range paths {
		if !sessionfile.Uploaded(root.ProjectID, path) {
			return errors.New("an app may name only files uploaded to this session's project with UploadFile")
		}
	}

	return nil
}

func inputFiles(paths []string, sender string) ([]sessionstore.File, string, error) {
	if len(paths) == 0 {
		return nil, "", nil
	}

	inspected, err := sessionfile.Inspect(paths)
	if err != nil {
		return nil, "", fmt.Errorf("inspect input files: %w", err)
	}

	files := make([]sessionstore.File, 0, len(inspected))
	for _, file := range inspected {
		files = append(files, sessionstore.File{Path: file.Path, Size: file.Size})
	}

	return files, sessionfile.Note(sender, inspected), nil
}
