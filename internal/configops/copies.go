package configops

import (
	"errors"
	"fmt"
	"os"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
)

const (
	// CopyBooted is the config the daemon last started with.
	CopyBooted Copy = ".booted"
	// CopyRefused is the config that the last rollback replaced.
	CopyRefused Copy = ".refused"
)

// Copy names a config kept beside config.yaml by the end of its file name.
type Copy string

// KeepBooted copies the config a daemon has just started with, so a failed boot returns to that one
// even when several changes, or a hand edit, came after it.
func (s *svc) KeepBooted(revision string) error {
	data, err := coagenthome.ReadOwnFile(s.configPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read booted config: %w", err)
	}

	if config.RevisionOf(data) != revision {
		return nil
	}

	if err := writeFileAtomic(s.configPath+string(CopyBooted), data); err != nil {
		return fmt.Errorf("keep booted config: %w", err)
	}

	return nil
}

func (s *svc) ReadCopy(kept Copy) ([]byte, error) {
	data, err := os.ReadFile(s.configPath + string(kept))
	if err != nil {
		return nil, fmt.Errorf("read config copy: %w", err)
	}

	return data, nil
}

// keepRefused leaves the operator what a rollback takes out of config.yaml.
func (s *svc) keepRefused() error {
	data, err := os.ReadFile(s.configPath)
	if err != nil {
		return fmt.Errorf("read refused config: %w", err)
	}

	if err := writeFileAtomic(s.configPath+string(CopyRefused), data); err != nil {
		return fmt.Errorf("keep refused config: %w", err)
	}

	return nil
}

// refusedBefore recognizes a rollback of p by both files it left: the refused one and the restored one.
func (s *svc) refusedBefore(p Pending, current string) bool {
	refusedInfo, err := os.Stat(s.configPath + string(CopyRefused))
	if err != nil {
		return false
	}

	marker, err := os.Stat(s.markerPath())
	if err != nil || refusedInfo.ModTime().Before(marker.ModTime()) {
		return false
	}

	refused, err := s.ReadCopy(CopyRefused)
	if err != nil || config.RevisionOf(refused) != p.NewHash {
		return false
	}

	restored, err := s.rollbackTarget(p)
	if err == nil && restored == nil {
		return current == ""
	}

	return err == nil && config.RevisionOf(restored) == current
}

// rollbackTarget is the config the daemon last started with, or the marker's backup when none was kept.
func (s *svc) rollbackTarget(p Pending) ([]byte, error) {
	data, err := s.ReadCopy(CopyBooted)
	if errors.Is(err, os.ErrNotExist) {
		if p.BakPath == "" {
			return nil, nil
		}

		data, err = os.ReadFile(p.BakPath)
	}

	if err != nil {
		return nil, fmt.Errorf("read backup %s: %w", p.BakPath, err)
	}

	return data, nil
}
