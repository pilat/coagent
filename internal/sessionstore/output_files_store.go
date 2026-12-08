package sessionstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	OutputAttributeFile = "file"
	outputFileSQL       = `json_extract(attributes, '$.` + OutputAttributeFile + `')`
)

// OutputFile returns only the file announced by this row of this session.
func (s *Store) OutputFile(ctx context.Context, sessionID, outputID int64) (*File, error) {
	var raw sql.NullString

	err := s.db.QueryRowContext(ctx, `SELECT `+outputFileSQL+` FROM session_outbox
		WHERE session_id = ? AND id = ?`, sessionID, outputID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !raw.Valid) {
		return nil, fmt.Errorf("output %d has no file", outputID)
	}

	if err != nil {
		return nil, fmt.Errorf("load output file: %w", err)
	}

	return decodeOutputFile(raw.String)
}

func decodeOutputFile(raw string) (*File, error) {
	var file *File
	if err := json.Unmarshal([]byte(raw), &file); err != nil {
		return nil, fmt.Errorf("decode output file: %w", err)
	}

	return file, nil
}
