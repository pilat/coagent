package backgroundprocess

import (
	"context"

	"github.com/pilat/coagent/internal/sessionwire"
)

func processInputs(ctx context.Context, ledger Store, sessionID int64) ([]*sessionwire.InboxInput, error) {
	return ledger.(*store).sessions.ListPending(ctx, sessionID)
}
