package daemon

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/sessionwire"
)

type blockingStartupProcesses struct {
	agent.Server
	request atomic.Uint64
	entered chan struct{}
	release chan struct{}
}

func TestManager_Shutdown(t *testing.T) {
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	mgr, s := h.mgr, h.store
	ctx := context.Background()
	pidA := testProject(t, s, t.TempDir())
	_, err := mgr.Send(ctx, pidA, "init", "", nil)
	require.NoError(t, err)
	pidB := testProject(t, s, t.TempDir())
	_, err = mgr.Send(ctx, pidB, "init", "", nil)
	require.NoError(t, err)
	mgr.Shutdown(t.Context(), 5*time.Second)
	remaining := runnerRunningCount(mgr.runners)
	assert.Zero(t, remaining, "all loops should be cleaned up after shutdown")
}

// Recovery is background work, but it must exit before shutdown lets its stores close.
func TestShutdownCancelsBackgroundRecovery(t *testing.T) {
	h := newHarness(t, harnessOptions{})
	links := &blockingRecoveryLinks{
		Store:       h.mgr.links,
		entered:     make(chan struct{}),
		cancelled:   make(chan struct{}),
		allowReturn: make(chan struct{}),
	}
	h.mgr.links = links
	require.NoError(t, h.mgr.Start(h.ctx))
	requireBarrierSignal(t, links.entered, "background recovery did not reach the cancellation boundary")
	shutdownDone := make(chan struct{})
	go func() {
		h.mgr.Shutdown(t.Context(), time.Second)
		close(shutdownDone)
	}()
	requireBarrierSignal(t, links.cancelled, "shutdown did not cancel background recovery")
	select {
	case <-shutdownDone:
		t.Fatal("shutdown returned before background recovery exited")
	default:
	}
	close(links.allowReturn)
	requireBarrierSignal(t, shutdownDone, "shutdown did not wait for background recovery")
}

// Runner cancellation must not wait for an unrelated background owner to join:
// the composition root may close persistence as soon as Shutdown returns.
func TestShutdownCancelsRunnersBeforeWaitingForWorkers(t *testing.T) {
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	mgr := h.mgr
	runnerCtx, cancel := context.WithCancel(context.Background())
	activeRunner := newRunner(
		cancel,
		t.TempDir(),
		&sessionwire.SessionRecord{ID: 1},
		waitingRunner{sessionID: 1},
		false,
	)
	_, registered := mgr.runners.register(activeRunner)
	require.True(t, registered)
	go func() { <-runnerCtx.Done(); activeRunner.Complete() }()
	workerCancelled := make(chan struct{})
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	t.Cleanup(unblock)
	require.True(t, mgr.life.Go("test.shutdown", func(ctx context.Context) {
		<-ctx.Done()
		close(workerCancelled)
		<-release
	}))
	shutdownDone := make(chan struct{})
	go func() { mgr.Shutdown(t.Context(), 5*time.Second); close(shutdownDone) }()
	requireBarrierSignal(t, workerCancelled, "shutdown did not cancel background workers")
	requireBarrierSignal(t, runnerCtx.Done(), "runner cancellation waited for worker shutdown")
	select {
	case <-shutdownDone:
		t.Fatal("shutdown returned before the background worker exited")
	default:
	}
	unblock()
	requireBarrierSignal(t, shutdownDone, "shutdown did not join the released worker and runner")
}

func TestShutdownWaitsForStartupProcessRecovery(t *testing.T) {
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	mgr := h.mgr
	root := h.createRoot(nil)
	now := time.Now().UTC()
	require.NoError(t, mgr.processStore.InsertProcess(h.ctx, sessionwire.Process{
		ID:            "startup-process",
		SessionID:     root,
		RootSessionID: root,
		ToolCallID:    "startup-call",
		OutputPath:    filepath.Join(t.TempDir(), "startup.output"),
		CreatedAt:     now,
		Deadline:      now.Add(time.Minute),
		State:         sessionwire.ProcessStateRunning,
	}))
	processes := &blockingStartupProcesses{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	h.decorateAgent = func(server agent.Server) agent.Server {
		processes.Server = server
		return processes
	}
	startupDone := make(chan error, 1)
	go func() { startupDone <- mgr.Start(t.Context()) }()
	requireBarrierSignal(t, processes.entered, "startup did not reach process recovery")
	shutdownDone := make(chan struct{})
	go func() { mgr.Shutdown(t.Context(), time.Second); close(shutdownDone) }()
	select {
	case <-shutdownDone:
		t.Fatal("shutdown returned before startup process recovery")
	case <-time.After(50 * time.Millisecond):
	}
	close(processes.release)
	require.ErrorIs(t, <-startupDone, errDaemonShuttingDown)
	requireBarrierSignal(t, shutdownDone, "shutdown did not join startup process recovery")
}

func (s *blockingStartupProcesses) Follow(ctx context.Context, consume func(message *agentv1.AttachResponse)) error {
	return s.Server.Follow(ctx, func(message *agentv1.AttachResponse) {
		if message.GetRecoverProcesses() != nil {
			s.request.Store(message.GetRequestId())
		}
		consume(message)
	})
}

func (s *blockingStartupProcesses) Answer(
	ctx context.Context,
	requestID uint64,
	previews map[string]sessionwire.OutputPreview,
	err error,
) error {
	if requestID == s.request.Load() {
		close(s.entered)
		<-s.release
	}
	return s.Server.Answer(ctx, requestID, previews, err)
}
