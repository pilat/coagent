package managers

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"connectrpc.com/connect/v2"
	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/managers/telegram"
)

// Connector opens a built-in manager's coagent.v1 connection, authenticated as that manager.
type Connector interface {
	Transport(managerID string) (connect.Transport, error)
}

// Runtime owns enabled managers and records their startup failures.
type Runtime struct {
	cfg       *config.Config
	connector Connector
	builder   func(config.ManagerEntry) (Manager, error)

	mu        sync.Mutex
	managers  []Manager
	startErrs map[string]error
}

// NewRuntime refuses an invalid managers section.
func NewRuntime(cfg *config.Config, connector Connector) (*Runtime, error) {
	if cfg.UnifiedConfig != nil {
		if err := checkEntries(cfg.UnifiedConfig); err != nil {
			return nil, err
		}
	}

	r := &Runtime{
		cfg:       cfg,
		connector: connector,
		builder:   nil,
	}
	r.builder = r.buildManager

	return r, nil
}

// Start brings up every enabled manager. A failure is recorded and skipped
// rather than fatal; repair the config by hand and `coagent restart`.
func (r *Runtime) Start(ctx context.Context) error {
	if r.cfg.UnifiedConfig == nil || len(r.cfg.UnifiedConfig.Managers) == 0 {
		return nil
	}

	log := logger.Ctx(ctx).Named("managers.runtime")
	started := make([]Manager, 0, len(r.cfg.UnifiedConfig.Managers))
	failed := make(map[string]error)
	conflicts := telegramTokenConflicts(r.cfg.UnifiedConfig.Managers)

	for _, entry := range r.cfg.UnifiedConfig.Managers {
		if entry.Enabled == nil || !*entry.Enabled {
			continue
		}

		if err := conflicts[entry.ID]; err != nil {
			failed[entry.ID] = err
			continue
		}

		mgr, err := r.startOne(ctx, entry)
		if err != nil {
			failed[entry.ID] = err

			log.Error("manager_start_failed", zap.String("manager", entry.ID), zap.Error(err))

			continue
		}

		started = append(started, mgr)
	}

	r.mu.Lock()
	r.managers = started
	r.startErrs = failed
	r.mu.Unlock()

	return nil
}

func telegramTokenConflicts(entries []config.ManagerEntry) map[string]error {
	byToken := make(map[string][]string)

	for _, entry := range entries {
		if entry.Driver == driverTelegram && entry.BotToken != "" && entry.Enabled != nil && *entry.Enabled {
			byToken[entry.BotToken] = append(byToken[entry.BotToken], entry.ID)
		}
	}

	conflicts := make(map[string]error)

	for _, ids := range byToken {
		if len(ids) < 2 {
			continue
		}

		slices.Sort(ids)

		message := fmt.Sprintf("telegram bot token is shared by managers %q", ids)
		for _, id := range ids {
			conflicts[id] = errors.New(message)
		}
	}

	return conflicts
}

func (r *Runtime) Stop(ctx context.Context) error {
	r.mu.Lock()
	list := r.managers
	r.managers = nil
	r.mu.Unlock()

	return r.stopManagers(ctx, list)
}

// RunningIDs lists managers that started, were not stopped, and whose loops are still
// up — `status` diffs it against the configured set to show enabled-but-down.
func (r *Runtime) RunningIDs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]string, 0, len(r.managers))

	for _, m := range r.managers {
		if !m.Alive() {
			continue
		}

		out = append(out, m.ID())
	}

	return out
}

// StartError reports a startup failure, scrubbed for display to the operator.
// It returns nil after a successful start, including when the manager died later.
func (r *Runtime) StartError(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	err := r.startErrs[id]
	if err == nil {
		return nil
	}

	return errors.New(logger.Redact(err.Error()))
}

func (r *Runtime) startOne(ctx context.Context, entry config.ManagerEntry) (Manager, error) {
	mgr, err := r.builder(entry)
	if err != nil {
		return nil, err
	}

	if err := mgr.Start(ctx); err != nil {
		return nil, fmt.Errorf("start manager %q: %w", mgr.ID(), err)
	}

	return mgr, nil
}

func (r *Runtime) stopManagers(ctx context.Context, list []Manager) error {
	var firstErr error

	for _, v := range slices.Backward(list) {
		if err := v.Stop(ctx); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("stop manager %q: %w", v.ID(), err)
		}
	}

	return firstErr
}

func (r *Runtime) buildManager(entry config.ManagerEntry) (Manager, error) {
	switch entry.Driver {
	case driverTelegram:
		transport, err := r.connector.Transport(entry.ID)
		if err != nil {
			return nil, fmt.Errorf("connect manager %q: %w", entry.ID, err)
		}

		mgr, err := telegram.New(entry, r.cfg.UnifiedConfig, transport)
		if err != nil {
			return nil, fmt.Errorf("create telegram manager: %w", err)
		}

		return mgr, nil
	default:
		return nil, fmt.Errorf("unknown manager driver %q", entry.Driver)
	}
}
