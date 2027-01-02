package pipelinestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
)

// Instructions returns the block's instructions from the run's stored document.
func (s *Store) Instructions(ctx context.Context, sessionID int64) (string, error) {
	definition, name, err := s.sessionDocument(ctx, sessionID)
	if err != nil {
		return "", err
	}

	for _, block := range definition.AllBlocks() {
		if block.Name == name {
			return block.Settings().Instructions, nil
		}
	}

	return "", nil
}

// Image returns the image of the session's run, or empty for a session of its own.
func (s *Store) Image(ctx context.Context, sessionID int64) (string, error) {
	definition, _, err := s.sessionDocument(ctx, sessionID)

	return definition.Image, err
}

func (s *Store) sessionDocument(ctx context.Context, sessionID int64) (controllerapi.Pipeline, string, error) {
	var definition controllerapi.Pipeline
	var block, document string

	err := s.db.QueryRowContext(ctx, `SELECT b.block, r.definition FROM run_blocks b JOIN runs r ON r.id = b.run_id
		WHERE b.session_id = ?`, sessionID).Scan(&block, &document)
	if errors.Is(err, sql.ErrNoRows) {
		return definition, "", nil
	}

	if err != nil {
		return definition, "", fmt.Errorf("load the block of session %d: %w", sessionID, err)
	}

	if err := json.Unmarshal([]byte(document), &definition); err != nil {
		return definition, "", fmt.Errorf("decode the pipeline of session %d: %w", sessionID, err)
	}

	return definition, block, nil
}
