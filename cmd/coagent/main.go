package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/sessionstore"
)

// catalogEnrichTimeout bounds the whole enrichment pass; individual catalog
// fetches carry their own shorter deadline.
const catalogEnrichTimeout = 30 * time.Second

// errRestartRequested is how runDaemon reports "come back on the new config".
// It is not a failure: bootDaemon execs once the deferred drain has released the
// database and the socket.
var errRestartRequested = errors.New("restart requested")

// errUnsupportedPlatform is the stable refusal for a binary cross-compiled to
// any OS other than Linux, before the guardian or service dispatch.
var errUnsupportedPlatform = errors.New("coagent supports Linux only")

// selfExecPath is where this binary lives, resolved at process start. It must be
// captured before anything can swap the file: after an update /proc/self/exe
// reads as "… (deleted)", while this path holds the new binary — which is
// exactly what the restart should exec.
var selfExecPath = resolveSelfExecPath()

type namedStop struct {
	name string
	fn   func(context.Context) error
}

type app struct {
	stops []namedStop
}

// startupState is everything the daemon needs and everything that can refuse to
// let it start. A pending-apply marker wraps the *whole* of it, not just the
// config parse: the failures a pre-write check cannot see — a cold catalog cache
// with models.dev unreachable, a model id that drifted out of the catalog — are
// exactly what the rollback exists for.
type startupState struct {
	cfg     *config.Config
	secrets config.Secrets
}

// core is what the control plane is wired onto. Every field names the exact
// capability runDaemon hands to a consumer; it is a return value, not a layer.
type core struct {
	controller     controllerapi.ManagerControllerFactory
	scheduleStore  schedule.Store
	scheduleSender schedule.SessionSender
	startDueRuns   schedule.Pass
	sessionStore   *sessionstore.Store
	applier        *configapply.Service
}

// ensureLinuxPlatform rejects a non-Linux build before it can reach any
// process-lifecycle behavior. The platform is injected at the entry seam so the
// refusal ordering is directly testable rather than implied by source order.
func ensureLinuxPlatform(goos string) error {
	if goos == "linux" {
		return nil
	}

	return fmt.Errorf("%w: refusing a binary built for %q; rebuild for linux", errUnsupportedPlatform, goos)
}

func resolveSelfExecPath() string {
	path, err := os.Executable()
	if err != nil {
		return os.Args[0]
	}

	return path
}

func (a *app) onStop(name string, fn func(context.Context) error) {
	a.stops = append(a.stops, namedStop{name: name, fn: fn})
}

func (a *app) shutdown(ctx context.Context) {
	log := logger.Named("main.shutdown")

	for _, v := range slices.Backward(a.stops) {
		s := v
		if err := s.fn(ctx); err != nil {
			log.Warn("component_stop_failed", zap.String("component", s.name), zap.Error(err))
		}
	}
}

func main() {
	os.Exit(run())
}

// run keeps os.Exit out of any deferred-cleanup scope: main calls it exactly
// once, after every defer in this function has already unwound.
func run() int {
	return runWith(
		runtime.GOOS,
		os.Args[1:],
		func(args []string) (bool, error) {
			if handled, err := processsupervisor.RunGuardian(args); handled {
				return true, err
			}

			if handled, err := runCommand(args); handled {
				return true, err
			}

			if handled, err := runSSH(args); handled {
				return true, err
			}

			return runAgent(args)
		},
		dispatch,
	)
}

// runWith is the entry seam with the platform injected. The platform guard is
// the first operation: a non-Linux binary must gain no process-lifecycle
// behavior — not even guardian execution — before it refuses.
func runWith(
	goos string,
	args []string,
	guardian func(args []string) (bool, error),
	disp func(ctx context.Context, args []string) int,
) int {
	if err := ensureLinuxPlatform(goos); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)

		return exitError
	}

	if handled, err := guardian(args); handled {
		if err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)

			return exitError
		}

		return exitOK
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return disp(ctx, args)
}

// execSelf replaces this process with the binary at the path captured at start.
// After an update that path holds the *new* binary, which is the point;
// /proc/self/exe would read as "… (deleted)" instead.
func execSelf() int {
	log := logger.Named("main.restart")
	log.Info("exec_self", zap.String("path", selfExecPath))

	// The path is os.Executable() captured at boot and the argv is this process's
	// own — nothing here comes from a request.
	//nolint:gosec // G702: re-executing this same binary with its own argv
	err := syscall.Exec(selfExecPath, os.Args, os.Environ())

	// Exec only returns on failure. Exiting non-zero is the recovery: the service
	// unit's Restart=on-failure brings the daemon back.
	log.Error("exec_failed", zap.String("path", selfExecPath), zap.Error(err))

	return 1
}

// logConfigStatus reports the unified-config load outcome; config itself stays
// a pure leaf and does not log.
func logConfigStatus(cfg *config.Config) {
	log := logger.Named("main")

	if cfg.UnifiedConfig == nil {
		log.Info("no config file", zap.String("path", config.DefaultUnifiedConfigFile))
		return
	}

	log.Info("config loaded",
		zap.Int("marketplaces", len(cfg.UnifiedConfig.Marketplaces)),
		zap.String("box_image", cfg.UnifiedConfig.Box.ImageName()),
	)

	if keys := cfg.UnifiedConfig.RemovedKeys; len(keys) > 0 {
		log.Warn("removed configuration keys ignored", zap.Strings("keys", keys))
	}

	if entries := cfg.UnifiedConfig.Managers; len(entries) > 0 {
		ids := make([]string, 0, len(entries))
		for _, entry := range entries {
			ids = append(ids, logger.Redact(entry.ID))
		}

		log.Warn(managersParked, zap.Strings("managers", ids))
	}
}

func runDaemon(
	ctx context.Context,
	state startupState,
	ops configops.Service,
	outcome *configops.Outcome,
) error {
	ctx, cancel := context.WithCancel(ctx)

	cfg, secrets := state.cfg, state.secrets
	a := &app{}
	// Stop order is the reverse of registration; each onStop below records its own.
	//nolint:contextcheck // shutdown runs after ctx is already canceled; needs its own bounded deadline
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer stopCancel()

		a.shutdown(stopCtx)
	}()
	// Announce every exit before components drain, including a configuration restart.
	defer cancel()

	// The single-instance guard comes before the database: two daemons on one
	// SQLite file under WAL corrupt each other silently.
	lock, err := acquireInstanceLock()
	if err != nil {
		return err
	}

	a.onStop("instance.lock", func(context.Context) error { return lock.release() })

	core, err := startCore(ctx, a, cfg, secrets, ops)
	if err != nil {
		return err
	}

	if err := core.applier.Booted(loadedRevision(cfg), outcome != nil && outcome.RolledBack); err != nil {
		logger.Ctx(ctx).Named("main.apply").Error("booted_config", zap.Error(err))
	}

	executor := schedule.NewExecutor(core.scheduleStore, core.scheduleSender, core.startDueRuns)
	executor.Start(ctx)

	a.onStop("schedule.executor", func(context.Context) error { executor.Stop(); return nil })

	// Answering starts with the bind, not with readiness: connect success is the
	// liveness test, so a bound socket nobody answers reads as a broken daemon.
	api, err := startLocalAPI(ctx, a, cfg, core.controller, parkedManagers{})
	if err != nil {
		return err
	}

	api.MarkReady()

	noticeConfigRollback(ctx, core.sessionStore, ops, outcome)

	select {
	case <-ctx.Done():
		return nil
	case <-core.applier.Restart():
		// The deferred shutdown replays every stop closure before this returns;
		// bootDaemon execs only after that drain, so the new image starts against
		// a released database and socket.
		return errRestartRequested
	}
}
