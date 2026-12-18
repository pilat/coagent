package sessionstore

import (
	"context"
	"database/sql"

	"github.com/pilat/coagent/internal/sessionwire"
)

func appendReferencedMessages(
	ctx context.Context,
	tx *sql.Tx,
	c sessionwire.Commit,
	result *sessionwire.CommitResult,
) error {
	return appendCommitMessages(ctx, tx, c.SessionID, c.Messages, result)
}
