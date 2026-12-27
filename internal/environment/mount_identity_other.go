//go:build !linux

package environment

import (
	"github.com/pilat/coagent/internal/sandboxpolicy"
)

type mountIdentity struct{}

func captureMounts(sandboxpolicy.Policy) []mountIdentity { return nil }

func (mountIdentity) stale() bool { return false }
