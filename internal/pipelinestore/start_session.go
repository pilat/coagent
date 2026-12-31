package pipelinestore

import (
	"context"
	"database/sql"
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// startSessionTx sends the message as text of the run, never as the human's: no command in it is obeyed.
func (s *Store) startSessionTx(
	ctx context.Context,
	tx *sql.Tx,
	current run,
	block controllerapi.Block,
	data pipeline.Values,
) error {
	settings := block.Settings()

	model, effort, err := s.settle(settings.Model, settings.Effort)
	if err != nil {
		return fmt.Errorf("choose the model of block %q: %w", block.Name, err)
	}

	if settings.Model != "" && settings.Model != model {
		logger.Ctx(ctx).Named("pipeline.start").Warn("block_model_not_configured", zap.Int64("run_id", current.id),
			zap.String("block", block.Name), zap.String("model", settings.Model), zap.String("running", model))
	}

	record, _, err := sessionstore.CreateRootTx(ctx, tx, sessionstore.RootCreate{
		ProjectID:      current.projectID,
		Name:           current.projectName,
		WorkDir:        current.workDir,
		Model:          model,
		ReasoningLevel: effort,
		Attributes:     map[string]any{controllerapi.SessionAttributeTitle: block.Name},
		Input: sessionstore.Input{
			Source:  sessionwire.InputSourceAgent,
			Content: data.Message(settings.Message),
			Attributes: map[string]any{
				sessionwire.InputAttributeSenderRun:  current.id,
				sessionwire.InputAttributeSenderName: fmt.Sprintf("run #%d", current.id),
			},
		},
	})
	if err != nil {
		return fmt.Errorf("create the session of block %q: %w", block.Name, err)
	}

	return insertExecutionTx(ctx, tx, current.id, block.Name, record.ID, controllerapi.BlockRunning)
}
