package environment

import (
	"fmt"
	"path/filepath"

	"github.com/pilat/coagent/internal/coagenthome"
)

// admitFolder refuses a project's folder whose mount would open more of the host than the project.
func admitFolder(folder, home string) error {
	if err := checkFolder(folder); err != nil {
		return err
	}

	resolved, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return fmt.Errorf("resolve directory %q: %w", folder, err)
	}

	// A command in some box may have put the link there to have another host folder mounted.
	if resolved != filepath.Clean(folder) {
		return fmt.Errorf("the path %s leads through a link; open the project by its real path %s", folder, resolved)
	}

	return keepHomeOut(folder, home)
}

// keepHomeOut protects coagent's secrets; only single projects and worktrees under its home may be mounted.
func keepHomeOut(folder, home string) error {
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		return fmt.Errorf("resolve coagent home: %w", err)
	}

	if inside(filepath.Join(home, coagenthome.ProjectsDirName), folder) ||
		inside(filepath.Join(home, coagenthome.WorktreesDirName), folder) {
		return nil
	}

	if folder == home || inside(folder, home) || inside(home, folder) {
		return fmt.Errorf("the project's folder %s would show its box coagent's own folder %s with its secrets; "+
			"use a folder that does not contain it", folder, home)
	}

	return nil
}
