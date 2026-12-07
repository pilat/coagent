package sandboxpolicy

import (
	"os"
	"path/filepath"
	"strconv"

	"github.com/pilat/coagent/internal/coagenthome"
)

// executionSocketPaths hold sockets whose services run commands for any caller with the
// operator's uid or group: runtime directories, container and VM engines, displays, multiplexers.
func executionSocketPaths() []string {
	paths := []string{
		"/run/user",
		"/var/run/docker.sock",
		"/run/podman",
		"/run/libvirt",
		"/var/lib/lxd",
		"/var/snap/lxd/common/lxd",
		"/var/lib/incus",
		"/var/snap/multipass/common/multipass_socket",
		"/run/screen",
		"/run/screens",
		"/tmp/.X11-unix",
		tmuxSocketDir(),
	}

	if home, err := coagenthome.UserHome(); err == nil {
		paths = append(paths, filepath.Join(home, ".screen"))
	}

	return paths
}

func tmuxSocketDir() string {
	return "/tmp/tmux-" + strconv.Itoa(os.Getuid())
}

// executionSocketMasks denies every execution-socket location whether or not it exists
// now, so the digest does not depend on which services happen to run.
func executionSocketMasks() []Entry {
	// tmux creates this 0700 directory on first use; owning it first keeps the mask over a server started later.
	_ = os.Mkdir(tmuxSocketDir(), 0o700)

	paths := executionSocketPaths()
	masks := make([]Entry, 0, len(paths))

	for _, path := range paths {
		anchor := path
		// Resolve root-owned parent links such as /var/run, never the last component:
		// any local user can plant a link in /tmp.
		if parent, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
			anchor = filepath.Join(parent, filepath.Base(path))
		}

		mask := Entry{Path: anchor, Action: ActionDeny, Mode: ModeReadOnly, Optional: true}
		masks = append(masks, mask.probeOptional())
	}

	return masks
}

// probeOptional records whether the target is a directory or socket right now;
// anything else, a planted link included, masks nothing.
func (e Entry) probeOptional() Entry {
	e.Kind, e.Present = KindDir, false

	info, err := os.Lstat(e.Path)
	if err != nil {
		return e
	}

	switch {
	case info.IsDir():
		e.Present = true
	case info.Mode()&os.ModeSocket != 0:
		e.Kind, e.Present = KindSocket, true
	}

	return e
}

// appendReasserting repeats each mask after an allow naming one of its ancestors,
// so only a rule naming the masked path or a path beneath it reopens it.
func appendReasserting(entries, group, masks []Entry) []Entry {
	for _, entry := range group {
		entries = append(entries, entry)
		if entry.Action != ActionAllow {
			continue
		}

		for _, mask := range masks {
			if entry.Path != mask.Path && pathWithin(entry.Path, mask.Path) {
				entries = append(entries, mask)
			}
		}
	}

	return entries
}
