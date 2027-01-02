package environment

import (
	"fmt"
	"path/filepath"

	"github.com/pilat/coagent/internal/coagenthome"
)

var boxPaths = []boxPath{
	{name: "/etc/passwd"},
	{name: "/etc/localtime"},
	{name: "/etc/profile.d/00-coagent-path.sh"},
	{name: "/etc/ssh/ssh_config.d/00-coagent.conf"},
	{name: "/usr/local/libexec/coagent-root"},
	{name: "/usr/local/bin/sudo"},
	{name: coagenthome.BoxTrustBundlePath},
	{name: "/etc/ssl/certs/ca-certificates.crt"},
	{name: boxRuntimeDir, tree: true},
	{name: "/proc", tree: true},
	{name: "/sys", tree: true},
	{name: "/dev", tree: true},
	{name: "/etc/hosts"},
	{name: "/etc/hostname"},
	{name: "/etc/resolv.conf"},
	// Docker uses either init path, depending on the image's links.
	{name: "/usr/sbin/docker-init"},
	{name: "/sbin/docker-init"},
}

type boxPath struct {
	name string
	tree bool
}

// admitFolder refuses a project's folder whose mount would open more of the host than the project.
func admitFolder(folder, home string) error {
	if err := keepBoxOut(filepath.Clean(folder)); err != nil {
		return err
	}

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

func keepBoxOut(folder string) error {
	for _, path := range boxPaths {
		if folder == path.name || inside(folder, path.name) || path.tree && inside(path.name, folder) {
			return fmt.Errorf("the project's folder %s overlaps the box's own path %s; "+
				"preparing or mounting the box could change the host; use a different project folder", folder, path.name)
		}
	}

	return nil
}

// keepHomeOut protects coagent's secrets; only single projects and worktrees under its home may be mounted.
func keepHomeOut(folder, home string) error {
	homes, err := coagenthome.HomePaths(home)
	if err != nil {
		return fmt.Errorf("resolve coagent home: %w", err)
	}

	for _, home := range homes {
		if folder == home || inside(folder, home) {
			return fmt.Errorf("the project's folder %s would show its box coagent's own folder %s with its secrets; "+
				"use a folder that does not contain it", folder, home)
		}
	}

	for _, home := range homes {
		if inside(filepath.Join(home, coagenthome.ProjectsDirName), folder) ||
			inside(filepath.Join(home, coagenthome.WorktreesDirName), folder) {
			return nil
		}
	}

	for _, home := range homes {
		if inside(home, folder) {
			return fmt.Errorf("the project's folder %s would show its box coagent's own folder %s with its secrets; "+
				"use a folder that does not contain it", folder, home)
		}
	}

	return nil
}
