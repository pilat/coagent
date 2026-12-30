package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/llm"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// bootDaemon loads configuration and runs the daemon in the foreground. This is
// what the service unit executes; every other verb is a socket client.
func bootDaemon(ctx context.Context) int {
	logger.Init(logger.WithConsoleOutput(os.Stderr), logger.WithSessionPrefix())

	ops, err := newConfigOps()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}

	pending, err := ops.LoadPending()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}

	state, bootErr := loadStartupState(ctx)

	var outcome *configops.Outcome

	if pending != nil {
		state, outcome, bootErr = resolvePendingApply(ctx, ops, *pending, state, bootErr)
	}

	if state.cfg != nil {
		logConfigStatus(state.cfg)
	}

	// No marker and a config that will not load stays fatal, exactly as before:
	// a hand-edited breakage keeps its loud failure.
	if bootErr != nil {
		fmt.Fprintf(os.Stderr, "%s\n", logger.Redact(bootErr.Error()))
		return 1
	}

	err = runDaemon(ctx, state, ops, outcome)

	if errors.Is(err, errRestartRequested) {
		return execSelf()
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", logger.Redact(err.Error()))
		return 1
	}

	return 0
}

// resolvePendingApply decides what this boot makes of a pending-apply marker,
// and re-runs the startup validation when it had to roll back.
func resolvePendingApply(
	ctx context.Context,
	ops configops.Service,
	pending configops.Pending,
	state startupState,
	bootErr error,
) (startupState, *configops.Outcome, error) {
	outcome, err := ops.ResolvePending(pending, bootErr)
	if err != nil {
		return state, nil, err
	}

	log := logger.Named("main.apply")

	fields := []zap.Field{
		zap.Bool("applied", outcome.Verdict.Applied),
		zap.Bool("rolled_back", outcome.RolledBack),
		zap.Int64("session_id", outcome.Pending.SessionID),
	}
	if bootErr != nil {
		fields = append(fields, zap.String("boot_error", logger.Redact(bootErr.Error())))
	}

	log.Info("pending_apply_resolved", fields...)

	if !outcome.RolledBack {
		return state, &outcome, bootErr
	}

	state, bootErr = loadStartupState(ctx)

	return state, &outcome, bootErr
}

// loadStartupState keeps a parsed config even when catalog validation refuses boot,
// so the selected config can be reported before its error.
func loadStartupState(ctx context.Context) (startupState, error) {
	cfg, secrets, err := config.NewConfig()
	if err != nil {
		return startupState{}, fmt.Errorf("config: %w", err)
	}

	logger.SetRedactedValues(cfg.SecretValues)

	// Model metadata comes from external catalogs, so a model whose limits cannot
	// be resolved is a config error — there is no override to fall back on.
	enrichCtx, cancelEnrich := context.WithTimeout(ctx, catalogEnrichTimeout)
	err = llm.EnrichCatalog(enrichCtx, cfg)

	cancelEnrich()

	if err != nil {
		return startupState{cfg: cfg, secrets: secrets}, fmt.Errorf("model catalog: %w", err)
	}

	return startupState{cfg: cfg, secrets: secrets}, nil
}

func newConfigOps() (configops.Service, error) {
	configPath, err := config.ExpandPath(config.DefaultUnifiedConfigFile)
	if err != nil {
		return nil, err
	}

	secretsPath, err := config.SecretsFilePath()
	if err != nil {
		return nil, err
	}

	return configops.New(configPath, secretsPath), nil
}

// loadedRevision is empty without a config file, as the hash of a missing one is.
func loadedRevision(cfg *config.Config) string {
	if cfg.UnifiedConfig == nil {
		return ""
	}

	return cfg.UnifiedConfig.Revision
}

func noticeConfigRollback(
	ctx context.Context,
	store *sessionstore.Store,
	ops configops.Service,
	outcome *configops.Outcome,
) {
	if outcome == nil {
		return
	}

	log := logger.Ctx(ctx).Named("main.apply")
	if outcome.RolledBack && outcome.Pending.SessionID != 0 {
		_, err := store.EnqueueOutput(ctx, sessionstore.OutputDraft{
			SessionID: outcome.Pending.SessionID,
			Type:      sessionwire.OutputMessage,
			Content:   "⚠️ Config change not applied — " + logger.Redact(outcome.Verdict.Reason()),
			SourceKey: "config_rollback:" + outcome.Pending.BakPath,
		})
		if err != nil {
			log.Error(
				"config_rollback_notice_failed",
				zap.Int64("session_id", outcome.Pending.SessionID),
				zap.Error(err),
			)
		}
	}

	if err := ops.ClearPending(outcome.Pending); err != nil {
		log.Error("clear_pending_apply_marker", zap.Error(err))
	}
}
