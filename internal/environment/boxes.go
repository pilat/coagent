package environment

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/procexec"
)

// PrepareBoxes renews what every box mounts and ends what an earlier server left running. An engine that does
// not answer is only logged: each session that needs it reports it, and stops its own box before using it.
func (s *svc) PrepareBoxes(ctx context.Context) error {
	dir, err := coagenthome.PrepareRuntimeDir()
	if err != nil {
		return fmt.Errorf("prepare the runtime directory of the boxes: %w", err)
	}

	if err := procexec.CopyImage(filepath.Join(dir, runtimeImage)); err != nil {
		return fmt.Errorf("copy the running image for the boxes: %w", err)
	}

	if err := copyTimeZone(filepath.Join(dir, runtimeZone)); err != nil {
		return err
	}

	if err := s.stopLeftBoxes(ctx); err != nil {
		logger.Ctx(ctx).Named("environment.box").Warn("stop_left_boxes", zap.Error(err))
	}

	return nil
}

func (s *svc) stopLeftBoxes(ctx context.Context) error {
	home, err := coagenthome.Dir()
	if err != nil {
		return fmt.Errorf("resolve coagent home of the boxes: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()

	ours := "label=" + boxHomeLabel + "=" + home

	running, err := s.docker.call(ctx, "ps", "--quiet", "--filter", ours)
	if err != nil {
		return err
	}

	if running == "" {
		return nil
	}

	return s.docker.stop(ctx, strings.Fields(running)...)
}

// The agent words schedule times, so a box must share the server's time zone.
func copyTimeZone(path string) error {
	zone, err := os.ReadFile("/etc/localtime")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read the server's time zone: %w", err)
	}

	if err := os.WriteFile(path, zone, 0o600); err != nil {
		return fmt.Errorf("copy the server's time zone for the boxes: %w", err)
	}

	return nil
}
