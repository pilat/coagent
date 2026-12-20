package builtin

import (
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/sessionwire"
)

// EffectivePolicy gives operator reads the same authority as the tree's file tools.
func EffectivePolicy(tree sessionwire.Tree) (sandboxpolicy.Policy, error) {
	if tree.WorkDir == "" || tree.Sandbox == nil {
		return sandboxpolicy.Policy{}, errors.New("tree work directory and sandbox are required")
	}

	if !tree.Sandbox.Enabled {
		return sandboxpolicy.Policy{}, nil
	}

	canonicalRoot, err := canonicalProjectRoot(tree.WorkDir)
	if err != nil {
		return sandboxpolicy.Policy{}, fmt.Errorf("resolve project root: %w", err)
	}

	tree.WorkDir = canonicalRoot

	config, err := bashSandboxConfig(StackConfig{
		ProjectID: tree.ProjectID,
		Tree:      tree,
	}, canonicalRoot)
	if err != nil {
		return sandboxpolicy.Policy{}, err
	}

	return config.Policy, nil
}
