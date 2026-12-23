//go:build linux

package environment

import (
	"golang.org/x/sys/unix"

	"github.com/pilat/coagent/internal/sandboxpolicy"
)

type mountIdentity struct {
	path     string
	object   mountObject
	recreate bool
}

type mountObject struct {
	major   uint32
	minor   uint32
	inode   uint64
	birth   unix.StatxTimestamp
	present bool
}

func captureMounts(policy sandboxpolicy.Policy) []mountIdentity {
	mounts := make([]mountIdentity, 0, len(policy.Entries))

	for _, entry := range policy.EffectiveEntries() {
		writable := entry.Action == sandboxpolicy.ActionAllow && entry.Mode == sandboxpolicy.ModeReadWrite

		mounts = append(mounts, mountIdentity{
			path:   entry.Path,
			object: inspectMount(entry.Path),
			recreate: writable && entry.Kind == sandboxpolicy.KindDir &&
				entry.Path != policy.ProjectRoot && entry.Path != policy.WorkDir,
		})
	}

	return mounts
}

func (m mountIdentity) stale() bool {
	current := inspectMount(m.path)
	if !current.present && !m.recreate {
		return false
	}

	return current != m.object
}

func inspectMount(path string) mountObject {
	var stat unix.Statx_t
	if unix.Statx(unix.AT_FDCWD, path, 0, unix.STATX_BASIC_STATS|unix.STATX_BTIME, &stat) != nil {
		return mountObject{}
	}

	return mountObject{
		major:   stat.Dev_major,
		minor:   stat.Dev_minor,
		inode:   stat.Ino,
		birth:   stat.Btime,
		present: true,
	}
}
