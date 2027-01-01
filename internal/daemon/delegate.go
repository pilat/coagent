package daemon

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// projectChatName is how a session sees the chat of its project as a sender.
const projectChatName = "the project's chat"

// delegate is an app, or a project's chat when chatID is set.
type delegate struct {
	app    string
	chatID int64
}

func (d delegate) provenance() map[string]any {
	if d.chatID != 0 {
		return map[string]any{
			sessionwire.InputAttributeSenderSessionID: d.chatID,
			sessionwire.InputAttributeSenderName:      projectChatName,
			sessionwire.InputAttributeSenderTitle:     projectChatName,
		}
	}

	return map[string]any{
		sessionwire.InputAttributeSenderApp:  d.app,
		sessionwire.InputAttributeSenderName: "app " + d.app,
	}
}

func (h delegatedHost) enqueueSent(
	ctx context.Context, from delegate, target *sessionwire.SessionRecord, input sessionstore.Input,
) error {
	err := h.s.store.WithTx(ctx, func(tx *sql.Tx) error {
		queued, err := sessionstore.EnqueueTx(ctx, tx, input)
		if err != nil {
			return fmt.Errorf("enqueue sent message: %w", err)
		}

		if from.chatID == 0 && queued.Input != nil && controllerapi.SpawnedByApp(target.Attributes) == from.app {
			return sessionstore.NameUntitledRootTx(ctx, tx, target.ID, input.TitleSource())
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	return nil
}
