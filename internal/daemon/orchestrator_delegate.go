package daemon

import (
	"context"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// delegate acts with human-delegated authority: an orchestrator root, or an app when root is nil.
type delegate struct {
	root *sessionwire.SessionRecord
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
