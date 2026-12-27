package environment

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	boxHomeLabel   = "coagent.home"
	boxFolderLabel = "coagent.folder"
	boxShapeLabel  = "coagent.shape"

	boxMemory      = "4g"
	boxProcesses   = "2048"
	boxRuntimeDir  = "/run/coagent"
	runtimeImage   = "coagent"
	runtimeZone    = "localtime"
	treeMark       = "COAGENT_TREE"
	boxPID         = "{{.State.Pid}}"
	containerState = `{{.State}} {{.Label "` + boxShapeLabel + `"}}`
)

var (
	//go:embed prepare_box.sh
	prepareBoxScript string
	//go:embed end_tree.sh
	endTreeScript string
	// Root in a box has what package managers and ending processes need, and nothing else.
	boxCapabilities = []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID", "KILL", "SETGID", "SETUID"}
	// The docker tool adds the operator's own proxies to a container unless each name is set.
	proxyVariables = []string{"HTTP_PROXY", "HTTPS_PROXY", "FTP_PROXY", "NO_PROXY", "ALL_PROXY"}
)

// start leaves a running container that shows exactly the checked folders.
func (b *box) start(ctx context.Context) error {
	if err := admitFolder(b.folder, b.home); err != nil {
		return err
	}

	mounts, err := b.findMounts()
	if err != nil {
		return err
	}

	args, err := b.createArgs(mounts)
	if err != nil {
		return err
	}

	if err := b.fit(ctx, args); err != nil {
		return err
	}

	if _, err := b.docker.call(ctx, "start", b.name); err != nil {
		return b.abandon(ctx, err)
	}

	if err := b.open(ctx, mounts); err != nil {
		return b.abandon(ctx, err)
	}

	b.mu.Lock()
	b.mounts = mounts
	b.mu.Unlock()

	return nil
}

func (b *box) fit(ctx context.Context, args []string) error {
	shape := shapeOf(args)

	state, err := b.docker.call(ctx, "ps", "--all", "--filter", "name=^"+b.name+"$", "--format", containerState)
	if err != nil {
		return fmt.Errorf("sessions run in Docker, and it cannot be used: %w", err)
	}

	// A server killed earlier may have left the container running on other folders.
	if state != "" {
		if err := b.docker.stop(ctx, b.name); err != nil {
			return err
		}
	}

	_, current, _ := strings.Cut(state, " ")
	if state != "" && current != shape {
		if _, err := b.docker.finish(ctx, "rm", b.name); err != nil {
			return err
		}
	}

	if current == shape {
		return nil
	}

	return b.create(ctx, args, shape)
}

func (b *box) create(ctx context.Context, args []string, shape string) error {
	folders, err := b.docker.folderLabels(ctx, boxHomeFilter(b.home), "name=^"+b.name+"$")
	if err != nil {
		return err
	}

	if folder, labelled := folders[b.name]; labelled && folder != b.folder {
		if _, err := b.docker.call(ctx, "volume", "rm", b.name); err != nil {
			return err
		}
	}

	if _, err := b.docker.call(ctx, "volume", "create",
		"--label", boxHomeLabel+"="+b.home, "--label", boxFolderLabel+"="+b.folder, b.name); err != nil {
		return err
	}

	create := slices.Concat(
		[]string{"create", "--quiet", "--name", b.name, "--label", boxShapeLabel + "=" + shape},
		args,
		[]string{b.image, "infinity"},
	)

	_, err = b.docker.call(ctx, create...)

	return err
}

// open admits agents only after the host has seen what the container really mounted.
func (b *box) open(ctx context.Context, mounts []boxMount) error {
	pid, err := b.docker.call(ctx, "inspect", "--format", boxPID, b.name)
	if err != nil {
		return err
	}

	if err := verifyMounts(pid, mounts); err != nil {
		return err
	}

	b.pid = pid

	prepare := []string{
		"exec", "--user=0:0", b.name, "sh", "-c", prepareBoxScript, "prepare_box",
		strconv.Itoa(os.Getuid()), strconv.Itoa(os.Getgid()),
	}

	_, err = b.docker.call(ctx, append(prepare, b.foldersAbove(mounts)...)...)

	return err
}

func (b *box) abandon(ctx context.Context, cause error) error {
	if err := b.docker.stop(ctx, b.name); err != nil {
		return fmt.Errorf("%w; the container may still run: %w", cause, err)
	}

	return cause
}

// foldersAbove lists what Docker makes, as root, in the box's home to hang the mounts on.
func (b *box) foldersAbove(mounts []boxMount) []string {
	home := filepath.Dir(b.home)
	folders := make([]string, 0, len(mounts))

	for _, mount := range mounts {
		folders = append(folders, parentsInside(home, mount.target)...)
	}

	return folders
}

func parentsInside(home, path string) []string {
	var parents []string
	for dir := filepath.Dir(path); inside(home, dir); dir = filepath.Dir(dir) {
		parents = append(parents, dir)
	}

	return parents
}

// A container keeps the arguments it was created with, so other ones need another container.
func shapeOf(args []string) string {
	sum := sha256.Sum256([]byte(strings.Join(args, "\x00")))

	return hex.EncodeToString(sum[:])
}
