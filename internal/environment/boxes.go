package environment

import (
	"context"
	"encoding/json"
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

	ours := "label=" + boxHomeLabel + "=" + home

	running, err := s.docker.finish(ctx, "ps", "--quiet", "--filter", ours)
	if err != nil {
		return err
	}

	var failures []error
	for name := range strings.FieldsSeq(running) {
		failures = append(failures, s.docker.stop(ctx, name))
	}

	volumes, err := s.docker.finish(ctx, "volume", "ls", "--filter", ours,
		"--format", `{{.Name}} {{json (.Label "`+boxFolderLabel+`")}}`)
	if err != nil {
		return errors.Join(append(failures, err)...)
	}

	for line := range strings.Lines(volumes) {
		failures = append(failures, s.removeOrphan(ctx, strings.TrimSuffix(line, "\n"), ours))
	}

	return errors.Join(failures...)
}

func (s *svc) removeOrphan(ctx context.Context, volume, ours string) error {
	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()

	name, label, _ := strings.Cut(volume, " ")

	var folder string
	if err := json.Unmarshal([]byte(label), &folder); err != nil {
		return fmt.Errorf("read the folder of box %s: %w", name, err)
	}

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
