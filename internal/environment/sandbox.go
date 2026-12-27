package environment

import (
	"fmt"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Sandbox selects the tree's authority before its agent can start any tool.
func (s *svc) Sandbox(workDir, repoRoot string) (sessionwire.Sandbox, error) {
	if s.cfg == nil || !s.cfg.Sandbox.Enabled {
		return sessionwire.Sandbox{}, nil
	}

	projectRules, err := sandboxpolicy.SelectProjectRules(s.cfg.Sandbox, workDir, repoRoot)
	if err != nil {
		return sessionwire.Sandbox{}, fmt.Errorf("select project sandbox rules: %w", err)
	}

	// An operator token lets a session send /config and lift its own sandbox.
	// Mask the directory so a token written later is hidden too.
	webDir, err := coagenthome.PrepareWebDir()
	if err != nil {
		return sessionwire.Sandbox{}, fmt.Errorf("prepare the masked web directory: %w", err)
	}

	socket, err := coagenthome.Join(coagenthome.AgentSocketFileName)
	if err != nil {
		return sessionwire.Sandbox{}, fmt.Errorf("resolve the masked agent socket: %w", err)
	}

	return sessionwire.Sandbox{
		Enabled:      true,
		Rules:        s.cfg.Sandbox.Rules,
		ProjectRules: projectRules,
		Masked:       []string{webDir, socket},
	}, nil
}
