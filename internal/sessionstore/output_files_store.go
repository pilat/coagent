package sessionstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/sessionwire"
)

const (
	outputFileSQL = `json_extract(attributes, '$.` + sessionwire.OutputAttributeFile + `')`
)

// OutputFile returns the file that this row of this session announces; nil when the row is missing or has none.
func (s *Store) OutputFile(ctx context.Context, sessionID, outputID int64) (*sessionwire.File, error) {
	var raw sql.NullString

	err := s.db.QueryRowContext(ctx, `SELECT `+outputFileSQL+` FROM session_outbox
		WHERE session_id = ? AND id = ?`, sessionID, outputID).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("load output file: %w", err)
	}

	// A missing row leaves the column NULL.
	return decodeOutputFile(raw)
}

func decodeOutputFile(raw sql.NullString) (*sessionwire.File, error) {
	var file *sessionwire.File
	if raw.Valid {
		if err := json.Unmarshal([]byte(raw.String), &file); err != nil {
			return nil, fmt.Errorf("decode file attribute: %w", err)
		}
	}

	return file, nil
}
