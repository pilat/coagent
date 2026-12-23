package processsupervisor

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/pilat/coagent/internal/procexec"
)

func (s *Supervisor) startGuardian(ctx context.Context, outputPath string) (*exec.Cmd, *os.File, error) {
	guardian, readyReader, leaseWriter, err := startGuardianProcess(ctx, outputPath)
	if err != nil {
		return nil, nil, err
	}
	defer readyReader.Close()
	defer procexec.CloseExtraFiles(guardian)

	ready := make(chan error, 1)

	go func() {
		ready <- readGuardianReady(readyReader)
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

func startGuardianProcess(ctx context.Context, outputPath string) (*exec.Cmd, *os.File, *os.File, error) {
	readyReader, readyWriter, err := os.Pipe()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("create guardian readiness pipe: %w", err)
	}

	leaseReader, leaseWriter, err := os.Pipe()
	if err != nil {
		_ = readyReader.Close()
		_ = readyWriter.Close()

		return nil, nil, nil, fmt.Errorf("create guardian lease pipe: %w", err)
	}

	guardian, err := newGuardianCommand(ctx, outputPath+".guard", readyWriter, leaseReader)
	if err != nil {
		_ = readyReader.Close()
		_ = readyWriter.Close()
		_ = leaseReader.Close()
		_ = leaseWriter.Close()

		return nil, nil, nil, err
	}

	guardian.SysProcAttr = guardianProcessSysProcAttr()
	if err := guardian.Start(); err != nil {
		procexec.CloseExtraFiles(guardian)

		_ = readyReader.Close()
		_ = leaseWriter.Close()

		return nil, nil, nil, fmt.Errorf("start process guardian: %w", err)
	}

	_ = readyWriter.Close()
	_ = leaseReader.Close()

	return guardian, readyReader, leaseWriter, nil
}

func readGuardianReady(reader *os.File) error {
	line, err := bufio.NewReader(reader).ReadString('\n')
	if err != nil {
		return fmt.Errorf("read process guardian readiness: %w", err)
	}

	line = strings.TrimSpace(line)
	if line != guardianReady {
		return fmt.Errorf("process guardian readiness: %s", line)
	}

	return nil
}
