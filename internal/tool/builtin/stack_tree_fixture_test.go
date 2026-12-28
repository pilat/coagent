package builtin

import "github.com/pilat/coagent/internal/sessionwire"

func stackTree(workDir string) sessionwire.Tree {
	return sessionwire.Tree{WorkDir: workDir}
}
