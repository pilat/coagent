package sessionstore

import (
	"context"
	"fmt"
)

// CheckLiveRoot verifies the root is available for chat.
func (s *Store) CheckLiveRoot(ctx context.Context, id int64) error {
	var found bool

	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions s WHERE s.id = ? AND `+
		liveChatRootSQL+`)`, id).Scan(&found)
	if err != nil {
		return fmt.Errorf("check live root: %w", err)
	}

	if !found {
		return fmt.Errorf("#%d is not a live session", id)
	}

	return nil
}
