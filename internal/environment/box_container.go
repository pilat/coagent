package environment

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pilat/coagent/internal/coagenthome"
)

const (
	boxHomeLabel   = "coagent.home"
	boxFolderLabel = "coagent.folder"
	boxShapeLabel  = "coagent.shape"
	boxImageLabel  = "coagent.image"

	boxMemory      = "4g"
	boxProcesses   = "2048"
	boxRuntimeDir  = coagenthome.BoxRuntimeDir
	runtimeImage   = coagenthome.BoxExecutableFileName
	runtimeZone    = "localtime"
	treeMark       = "COAGENT_TREE"
	boxPID         = "{{.State.Pid}}"
	containerState = `{{.ID}} {{.State}} {{.Label "` + boxShapeLabel + `"}} {{.Label "` + boxImageLabel + `"}}`
)

var (
	//go:embed prepare_box.sh
	prepareBoxScript string
	//go:embed end_tree.sh
	endTreeScript string
	// Root in a box has what package managers and ending processes need, and nothing else.
	boxCapabilities = []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID", "KILL", "SETGID", "SETUID"}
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

	if _, err := b.docker.call(ctx, "start", b.containerID); err != nil {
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

	id, current, err := b.container(ctx)
	if err != nil {
		return fmt.Errorf("sessions run in Docker, and it cannot be used: %w", err)
	}

	// A server killed earlier may have left the container running on other folders.
	if id != "" {
		if err := b.docker.stop(ctx, id); err != nil {
			return err
		}
	}

	if id != "" && current != shape {
		if _, err := b.docker.finish(ctx, "rm", id); err != nil {
			return err
		}
	}

	if current == shape {
		b.containerID = id

		return nil
	}

	return b.create(ctx, args, shape)
}

func (b *box) create(ctx context.Context, args []string, shape string) error {
	volume := b.nameFilter(volumeCommand)

	folders, err := b.docker.folderLabels(ctx, boxHomeFilter(b.home), volume)
	if err != nil {
		return err
	}

	if folder, labelled := folders[b.volume]; labelled && folder != b.folder {
		if err := b.removeEarlierProject(ctx); err != nil {
			return err
		}
	}

	if _, err := b.docker.call(ctx, "volume", "create",
		"--label", boxHomeLabel+"="+b.home, "--label", boxFolderLabel+"="+b.folder, b.volume); err != nil {
		return err
	}

	create := slices.Concat(
		[]string{
			"create", quietFlag, "--name", b.name, "--label", boxShapeLabel + "=" + shape,
			// Written even when empty: a container takes over its image's labels.
			"--label", boxImageLabel + "=" + b.named,
		},
		args,
		[]string{b.image, "infinity"},
	)

	id, err := b.docker.call(ctx, create...)
	if err != nil {
		return err
	}

	folders, err = b.docker.folderLabels(ctx, boxHomeFilter(b.home), volume)
	if err == nil && folders[b.volume] != b.folder {
		err = b.volumeRefusal("is not labelled for this project")
	}

	if err != nil {
		_, removeErr := b.docker.finish(ctx, "rm", id)

		return errors.Join(err, removeErr)
	}

	b.containerID = id

	return nil
}

// removeEarlierProject clears a volume whose project had this id before, with all boxes on it.
func (b *box) removeEarlierProject(ctx context.Context) error {
	if err := b.docker.removeContainers(ctx, boxHomeFilter(b.home), volumeFilter(b.volume)); err != nil {
		return err
	}

	_, err := b.docker.call(ctx, "volume", "rm", b.volume)

	return err
}

// open admits agents only after the host has seen what the container really mounted.
func (b *box) open(ctx context.Context, mounts []boxMount) error {
	pid, err := b.docker.call(ctx, "inspect", "--format", boxPID, b.containerID)
	if err != nil {
		return err
	}

	if err := verifyMounts(pid, mounts); err != nil {
		return err
	}

	b.pid = pid

	prepare := []string{
		"exec", "--user=0:0", b.containerID, "sh", "-c", prepareBoxScript, "prepare_box",
		strconv.Itoa(os.Getuid()), strconv.Itoa(os.Getgid()),
	}

	_, err = b.docker.call(ctx, append(prepare, b.foldersAbove(mounts)...)...)

	return err
}

func (b *box) abandon(ctx context.Context, cause error) error {
	if err := b.docker.stop(ctx, b.containerID); err != nil {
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
