package processsupervisor

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Supervisors are replaced per tree, but process IDs share one ledger key space.
var processIDs atomic.Int64

func (s *Processes) launch(
	ctx context.Context,
	spec Spec,
	spawn func(ctx context.Context) (*exec.Cmd, error),
) (*Process, error) {
	processCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))

	process := newProcess(s.supervisor, s.ledger, cancel)

	cmd, err := spawn(processCtx)
	if err != nil {
		cancel()

		return nil, fmt.Errorf("spawn background process: %w", err)
	}
	defer func() {
		for _, file := range cmd.ExtraFiles {
			_ = file.Close()
		}

		cmd.ExtraFiles = nil
	}()

	collector, record, err := s.prepareOutput(spec, func() { process.stop(sessionwire.ProcessIntentOutputLimit) })
	if err != nil {
		cancel()

		return nil, err
	}

	guardian, leaseWriter, err := s.supervisor.startGuardian(processCtx, record.OutputPath)
	if err != nil {
		_ = collector.Close()

		cancel()

		return nil, err
	}

	processGroup := guardian.Process.Pid
	cmd.SysProcAttr = commandProcessSysProcAttr(processGroup)
	cmd.Cancel = func() error {
		if err := killProcessGroup(processGroup); err != nil {
			return fmt.Errorf("cancel process group: %w", err)
		}

		return nil
	}
	cmd.WaitDelay = drainTimeout

	cmd.Stdout = collector
	cmd.Stderr = collector

	process.cmd = cmd
	process.guardian = guardian
	process.leaseWriter = leaseWriter
	process.processGroup = processGroup
	process.collector = collector
	process.record = record

	if err := cmd.Start(); err != nil {
		_ = leaseWriter.Close()
		_ = guardian.Wait()
		_ = collector.Close()

		cancel()

		return nil, fmt.Errorf("start background process: %w", err)
	}

	return process, nil
}

func (s *Supervisor) startGuardian(ctx context.Context, outputPath string) (*exec.Cmd, *os.File, error) {
	readyReader, readyWriter, err := os.Pipe()
	if err != nil {
		return nil, nil, fmt.Errorf("create guardian readiness pipe: %w", err)
	}
	defer readyReader.Close()

	leaseReader, leaseWriter, err := os.Pipe()
	if err != nil {
		_ = readyWriter.Close()

		return nil, nil, fmt.Errorf("create guardian lease pipe: %w", err)
	}

	guardian := newGuardianCommand(ctx, outputPath+".guard", readyWriter, leaseReader)

	guardian.SysProcAttr = guardianProcessSysProcAttr()
	if err := guardian.Start(); err != nil {
		_ = readyWriter.Close()
		_ = leaseReader.Close()
		_ = leaseWriter.Close()

		return nil, nil, fmt.Errorf("start process guardian: %w", err)
	}

	_ = readyWriter.Close()
	_ = leaseReader.Close()

	ready := make(chan error, 1)

	go func() {
		line, readErr := bufio.NewReader(readyReader).ReadString('\n')
		if readErr != nil {
			ready <- fmt.Errorf("read process guardian readiness: %w", readErr)

			return
		}

		line = strings.TrimSpace(line)
		if line != guardianReady {
			ready <- fmt.Errorf("process guardian readiness: %s", line)

			return
		}

		ready <- nil
	}()

	fail := func(err error) (*exec.Cmd, *os.File, error) {
		_ = leaseWriter.Close()
		_ = guardian.Process.Kill()
		_ = guardian.Wait()

		return nil, nil, err
	}

	select {
	case err := <-ready:
		if err != nil {
			return fail(err)
		}

		return guardian, leaseWriter, nil
	case <-ctx.Done():
		return fail(fmt.Errorf("arm process guardian: %w", ctx.Err()))
	case <-time.After(joinGrace):
		return fail(errors.New("arm process guardian: readiness timeout"))
	}
}

func (s *Processes) prepareOutput(
	spec Spec,
	onOverflow func(),
) (*collector, sessionwire.Process, error) {
	processID := s.supervisor.newProcessID()

	name, err := coagenthome.ProcessOutputName(s.projectID, s.sessionID, processID)
	if err != nil {
		return nil, sessionwire.Process{}, fmt.Errorf("name process output: %w", err)
	}

	outputPath := filepath.Join(s.supervisor.outputRoot, name)
	outputDir := filepath.Dir(outputPath)

	if err := os.MkdirAll(outputDir, 0o700); err != nil {
		return nil, sessionwire.Process{}, fmt.Errorf("create process output dir: %w", err)
	}

	file, err := os.OpenFile(outputPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, sessionwire.Process{}, fmt.Errorf("create process output file: %w", err)
	}

	now := time.Now()

	record := sessionwire.Process{
		ID:         processID,
		SessionID:  s.sessionID,
		ToolCallID: spec.ToolCallID,
		OutputPath: outputPath,
		Deadline:   now.Add(spec.Deadline),
		CreatedAt:  now,
		State:      sessionwire.ProcessStateRunning,
		Command:    spec.Command,
	}
	if spec.Advertise {
		record.AdvertisedAt = &now
	}

	collector := newCollector(file, sessionwire.MaxProcessOutputBytes, onOverflow)

	return collector, record, nil
}

func (*Supervisor) newProcessID() string {
	return fmt.Sprintf("%s%d_%d", sessionwire.ProcessIDPrefix, time.Now().UnixNano(), processIDs.Add(1))
}

func killGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}

	processGroup := cmd.Process.Pid
	if cmd.SysProcAttr != nil && cmd.SysProcAttr.Pgid > 0 {
		processGroup = cmd.SysProcAttr.Pgid
	}

	return killProcessGroup(processGroup)
}

func killProcessGroup(processGroup int) error {
	if processGroup <= 0 {
		return nil
	}

	if err := syscall.Kill(-processGroup, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("kill process group: %w", err)
	}

	return nil
}
