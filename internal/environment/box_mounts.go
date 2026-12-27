package environment

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pilat/coagent/internal/coagenthome"
)

const mountInfoFields = 5

// The kernel escapes these characters in the paths it prints.
var mountInfoText = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)

// boxMount is one host folder in a box; its source has no links left in its path.
type boxMount struct {
	source   string
	target   string
	readOnly bool
	found    os.FileInfo
}

type mountPoint struct {
	device string
	root   string
	target string
}

func (b *box) findMounts() ([]boxMount, error) {
	processes, err := coagenthome.ProcessProjectDir(b.projectID)
	if err != nil {
		return nil, fmt.Errorf("resolve process directory of a box: %w", err)
	}

	if err := os.MkdirAll(processes, 0o700); err != nil {
		return nil, fmt.Errorf("create process directory of a box: %w", err)
	}

	runtime, err := coagenthome.Join(coagenthome.RuntimeDirName)
	if err != nil {
		return nil, fmt.Errorf("resolve runtime directory of a box: %w", err)
	}

	// The coagent home may be reached through a link. The project's folder was checked and is not resolved again.
	resolvedProcesses, err := filepath.EvalSymlinks(processes)
	if err != nil {
		return nil, fmt.Errorf("resolve a folder of the box: %w", err)
	}

	resolvedRuntime, err := filepath.EvalSymlinks(runtime)
	if err != nil {
		return nil, fmt.Errorf("resolve a folder of the box: %w", err)
	}

	mounts := []boxMount{
		{source: b.folder, target: b.folder},
		{source: resolvedProcesses, target: processes},
		{source: resolvedRuntime, target: boxRuntimeDir, readOnly: true},
	}

	for i, mount := range mounts {
		mounts[i].found, err = os.Stat(mount.source)
		if err != nil {
			return nil, fmt.Errorf("inspect a folder of the box: %w", err)
		}
	}

	return mounts, nil
}

// A missing folder is not a replaced one; CheckFolder names it.
func (m boxMount) replaced() bool {
	current, err := os.Stat(m.source)

	return err == nil && !os.SameFile(m.found, current)
}

// verifyMounts compares the container's mounts, as the kernel reports them, with the checked folders:
// Docker resolves each path again at every start, when another box may have swapped it for a link.
func verifyMounts(pid string, mounts []boxMount) error {
	host, err := readMountPoints("self")
	if err != nil {
		return err
	}

	container, err := readMountPoints(pid)
	if err != nil {
		return err
	}

	for _, mount := range mounts {
		want := sourceOf(host, mount.source)
		if got := sourceOf(container, mount.target); got != want {
			return fmt.Errorf("the folder %s changed while its box was starting; try again", mount.source)
		}
	}

	return nil
}

// sourceOf names the device and the place on it that a path shows. The last mount on a path hides earlier ones.
func sourceOf(points []mountPoint, path string) mountPoint {
	var holder mountPoint

	for _, point := range points {
		if len(point.target) >= len(holder.target) && (point.target == path || inside(point.target, path)) {
			holder = point
		}
	}

	return mountPoint{
		device: holder.device,
		root:   filepath.Join(holder.root, strings.TrimPrefix(path, holder.target)),
	}
}

func readMountPoints(process string) ([]mountPoint, error) {
	data, err := os.ReadFile("/proc/" + process + "/mountinfo")
	if err != nil {
		return nil, fmt.Errorf("read the mounts of a box: %w", err)
	}

	var points []mountPoint

	for line := range strings.Lines(string(data)) {
		fields := strings.Split(strings.TrimSuffix(line, "\n"), " ")
		if len(fields) < mountInfoFields {
			return nil, fmt.Errorf("read the mounts of a box: unexpected line %q", line)
		}

		points = append(points, mountPoint{
			device: fields[2],
			root:   mountInfoText.Replace(fields[3]),
			target: mountInfoText.Replace(fields[4]),
		})
	}

	return points, nil
}

func inside(folder, path string) bool {
	return path != folder && strings.HasPrefix(path, strings.TrimSuffix(folder, "/")+"/")
}
