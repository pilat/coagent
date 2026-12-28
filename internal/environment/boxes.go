package environment

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/procexec"
)

// PrepareBoxes renews mounted runtime files and ends an earlier server's boxes.
// An unavailable engine is logged; each session retries before using its box.
func (s *svc) PrepareBoxes(ctx context.Context) error {
	dir, err := coagenthome.PrepareRuntimeDir()
	if err != nil {
		return fmt.Errorf("prepare the runtime directory of the boxes: %w", err)
	}

	if err := procexec.CopyImage(filepath.Join(dir, runtimeImage)); err != nil {
		return fmt.Errorf("copy the running image for the boxes: %w", err)
	}

	zone, err := readTimeZone()
	if err != nil {
		return err
	}

	if err := writeRuntimeFiles(dir, zone, s.boxFiles); err != nil {
		return err
	}

	if err := s.settleBoxes(ctx); err != nil {
		logger.Ctx(ctx).Named("environment.box").Warn("settle_boxes", zap.Error(err))
	}

	return nil
}

func (s *svc) settleBoxes(ctx context.Context) error {
	home, err := coagenthome.Dir()
	if err != nil {
		return fmt.Errorf("resolve coagent home of the boxes: %w", err)
	}

	ours := boxHomeFilter(home)

	running, err := s.docker.finish(ctx, "ps", "--quiet", "--filter", ours)
	if err != nil {
		return err
	}

	var failures []error
	for name := range strings.FieldsSeq(running) {
		failures = append(failures, s.docker.stop(ctx, name))
	}

	volumes, err := s.docker.folderLabels(context.WithoutCancel(ctx), ours)
	if err != nil {
		return errors.Join(append(failures, err)...)
	}

	for name, folder := range volumes {
		failures = append(failures, s.removeOrphan(ctx, name, folder, ours))
	}

	return errors.Join(failures...)
}

func (s *svc) removeOrphan(ctx context.Context, name, folder, ours string) error {
	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()

	if !filepath.IsAbs(folder) || filepath.Clean(folder) != folder ||
		!errors.Is(checkFolder(folder), ErrFolderMissing) {
		return nil
	}

	container, err := s.docker.call(ctx, "ps", "--all", "--quiet", "--filter", ours, "--filter", "name=^"+name+"$")
	if err != nil {
		return err
	}

	if container != "" {
		if _, err := s.docker.call(ctx, "rm", "--force", name); err != nil {
			return err
		}
	}

	_, err = s.docker.call(ctx, "volume", "rm", name)

	return err
}

func writeRuntimeFiles(dir string, zone []byte, files map[string][]byte) error {
	all := make(map[string][]byte, len(files)+1)
	maps.Copy(all, files)

	if zone != nil {
		all[runtimeZone] = zone
	}

	for name, content := range all {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			return fmt.Errorf("write %s for the boxes: %w", name, err)
		}
	}

	return nil
}

// The agent words schedule times, so a box must share the server's time zone.
func readTimeZone() ([]byte, error) {
	zone, err := os.ReadFile("/etc/localtime")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read the server's time zone: %w", err)
	}

	return zone, nil
}
