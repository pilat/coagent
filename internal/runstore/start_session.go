package runstore

import (
	"context"
	"database/sql"
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// startSessionTx sends the message as text of the run, never as the human's: no command in it is obeyed.
func (s *Store) startSessionTx(
	ctx context.Context,
	tx *sql.Tx,
	at walk,
	block controllerapi.Block,
	text string,
) error {
	settings := block.Settings()

	model, effort, err := s.settle(settings.Model, settings.Effort)
	if err != nil {
		return fmt.Errorf("choose the model of block %q: %w", block.Name, err)
	}

	if settings.Model != "" && settings.Model != model {
		logger.Ctx(ctx).Named("pipeline.start").Warn("block_model_not_configured", zap.Int64("run_id", at.id),
			zap.String("block", block.Name), zap.String("model", settings.Model), zap.String("running", model))
	}

	title := block.Name
	if at.forEach() != nil {
		title = fmt.Sprintf("%s, item %d", block.Name, at.item)
	}

	record, _, err := sessionstore.CreateRootTx(ctx, tx, sessionstore.RootCreate{
		ProjectID:      at.projectID,
		Name:           at.projectName,
		WorkDir:        at.workDir,
		Model:          model,
		ReasoningLevel: effort,
		Attributes:     map[string]any{controllerapi.SessionAttributeTitle: title},
		Input: sessionstore.Input{
			Source:  sessionwire.InputSourceAgent,
			Content: text,
			Attributes: map[string]any{
				sessionwire.InputAttributeSenderRun:  at.id,
				sessionwire.InputAttributeSenderName: fmt.Sprintf("run #%d", at.id),
			},
		},
	})
	if err != nil {
		return fmt.Errorf("create the session of block %q: %w", block.Name, err)
	}

	_, err = insertExecutionTx(ctx, tx, at, block.Name, record.ID, controllerapi.BlockRunning)

	return err
}
