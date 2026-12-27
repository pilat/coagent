package environment

import (
	"errors"

	"github.com/pilat/coagent/internal/controllerapi"
)

// Environment identifies a work directory and owns rollback until its root exists.
type Environment struct {
	WorkDir  string
	Name     string
	repoRoot string
	remove   func() error
}

// Abandon preserves the original failure and any failure to undo the newly created state.
func (e Environment) Abandon(err error) error {
	if e.remove == nil {
		return err
	}

	return errors.Join(err, e.remove())
}

// StampAttributes attests the shared git directory for session confinement.
func (e Environment) StampAttributes(attributes map[string]any) {
	if e.repoRoot != "" {
		attributes["repo_root"] = e.repoRoot
		attributes[controllerapi.SessionAttributeWorktreeOrigin] = controllerapi.WorktreeOriginController
	}
}
