package environment

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/pilat/coagent/internal/projectpath"
)

// CreateProject creates or reopens a named directory directly under the projects root.
func (s *svc) CreateProject(_ context.Context, name string) (Environment, error) {
	return openProject(projectpath.ResolveRoot(s.cfg), name)
}

// CreateTemporaryProject reopens a named temporary project or exclusively creates an unnamed one.
func (s *svc) CreateTemporaryProject(_ context.Context, name string) (Environment, error) {
	root := projectpath.ResolveTemporaryRoot(s.cfg)
	if name == "" {
		return generateTemporaryProject(root)
	}

	return openProject(root, name)
}

func openProject(root, name string) (Environment, error) {
	name, err := projectpath.SanitizeName(name)
	if err != nil {
		return Environment{}, fmt.Errorf("sanitize project name: %w", err)
	}

	path := filepath.Join(root, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		return Environment{}, fmt.Errorf("create project dir: %w", err)
	}

	return Environment{
		WorkDir: path,
		Name:    name,
	}, nil
}

// Generated names must never reopen an existing directory.
func generateTemporaryProject(root string) (Environment, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return Environment{}, fmt.Errorf("create temporary root: %w", err)
	}

	suffix := make([]byte, 2)
	if _, err := rand.Read(suffix); err != nil {
		return Environment{}, fmt.Errorf("generate project name: %w", err)
	}

	name := "tmp-" + time.Now().Format("0102-1504") + "-" + hex.EncodeToString(suffix)

	path := filepath.Join(root, name)
	if err := os.Mkdir(path, 0o755); err != nil {
		return Environment{}, fmt.Errorf("create project dir: %w", err)
	}

	return Environment{
		WorkDir: path,
		Name:    name,
	}, nil
}
