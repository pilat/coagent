package daemon

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// projectChatName is how a session sees the chat of its project as a sender.
const projectChatName = "the project's chat"

// delegate acts with human-delegated authority: an orchestrator root, a project's chat, or an app when root is nil.
type delegate struct {
	root *sessionwire.SessionRecord
	chat bool
	app  string
}

func (d delegate) started(lineage []int64, target *sessionwire.SessionRecord) bool {
	if d.root != nil {
		return slices.Contains(lineage, controllerapi.SpawnedBy(target.Attributes))
	}

	return controllerapi.SpawnedByApp(target.Attributes) == d.app
}

func (d delegate) actor() orchestrator.Actor {
	if d.root != nil {
		return orchestrator.Actor{Session: d.root.ID}
	}

	return orchestrator.Actor{App: d.app}
}

func (h orchestratorHost) provenance(ctx context.Context, from delegate) (map[string]any, error) {
	actor := from.actor()
	if from.root == nil {
		return map[string]any{
			sessionwire.InputAttributeSenderApp:  actor.App,
			sessionwire.InputAttributeSenderName: "app " + actor.App,
		}, nil
	}

	if from.chat {
		return map[string]any{
			sessionwire.InputAttributeSenderSessionID: actor.Session,
			sessionwire.InputAttributeSenderName:      projectChatName,
			sessionwire.InputAttributeSenderTitle:     projectChatName,
		}, nil
	}

	project, err := h.s.store.GetProjectName(ctx, from.root.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("load sender project: %w", err)
	}

	title, _ := from.root.Attributes[controllerapi.SessionAttributeTitle].(string)

	return map[string]any{
		sessionwire.InputAttributeSenderSessionID: actor.Session,
		sessionwire.InputAttributeSenderName:      sessionstore.ChatDisplayName(project, title),
		sessionwire.InputAttributeSenderTitle:     title,
	}, nil
}

func (h orchestratorHost) enqueueSent(
	ctx context.Context, from delegate, target *sessionwire.SessionRecord, input sessionstore.Input,
) (bool, error) {
	var unread bool

	err := h.s.store.WithTx(ctx, func(tx *sql.Tx) error {
		queued, err := sessionstore.EnqueueTx(ctx, tx, input)
		if err != nil {
			return fmt.Errorf("enqueue sent message: %w", err)
		}

		if from.root == nil {
			if queued.Input != nil && controllerapi.SpawnedByApp(target.Attributes) == from.app {
				return sessionstore.NameUntitledRootTx(ctx, tx, target.ID, input.TitleSource())
			}

			return nil
		}

		if from.chat {
			return nil
		}

		unread, err = sessionstore.ArmWatchTx(ctx, tx, from.root.ID, target.ID, false)
		if err != nil {
			return fmt.Errorf("arm sent session watch: %w", err)
		}

		return nil
	})
	if err != nil {
		return false, fmt.Errorf("%w", err)
	}

	return unread, nil
}
