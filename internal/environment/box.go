package environment

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
)

// box is one container on its project's volume. The container runs only while an agent is inside.
type box struct {
	docker       docker
	projectID    int64
	folder       string
	home         string
	name         string
	volume       string // Holds the home files of all the project's boxes.
	image        string
	named        string // The image as pipelines name it; empty for the default image.
	trust        bool
	entryTimeout time.Duration

	turn        chan struct{} // Held by the one start, entry or stop in progress.
	inside      int           // Guarded by turn.
	pid         string        // Of the start whose mounts were compared; guarded by turn.
	containerID string        // A reused name must never redirect an admitted agent's lifecycle calls.

	mu     sync.Mutex
	mounts []boxMount
}

func (s *svc) projectBox(ref BoxRef) (*box, error) {
	if err := config.CheckBoxImage(s.imageOf(ref)); err != nil {
		return nil, fmt.Errorf("the box's image %w", err)
	}

	home, err := coagenthome.Dir()
	if err != nil {
		return nil, fmt.Errorf("resolve coagent home of a box: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	key := boxKey{projectID: ref.ProjectID, image: ref.Image}
	if existing := s.boxes[key]; existing != nil {
		return existing, nil
	}

	created := &box{
		docker:       s.docker,
		projectID:    ref.ProjectID,
		folder:       ref.WorkDir,
		home:         home,
		name:         boxName(home, ref.ProjectID, ref.Image),
		volume:       volumeName(home, ref.ProjectID),
		image:        s.imageOf(ref),
		named:        ref.Image,
		turn:         make(chan struct{}, 1),
		entryTimeout: dockerTimeout,
	}
	_, created.trust = s.boxFiles[coagenthome.EgressCertificateFileName]

	s.boxes[key] = created

	return created, nil
}

func (s *svc) imageOf(ref BoxRef) string {
	switch {
	case ref.Image != "":
		return ref.Image
	case s.cfg != nil:
		return s.cfg.Box.ImageName()
	default:
		return config.BoxConfig{}.ImageName()
	}
}

// enter keeps the turn until bootstrap admission, so exec cannot overlap an unchecked start.
func (b *box) enter(ctx context.Context) (func(), error) {
	select {
	case b.turn <- struct{}{}:
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for the project's box: %w", ctx.Err())
	}

	release := func() { <-b.turn }

	current := false
	var err error

	if b.inside > 0 {
		current, err = b.unchanged(ctx)
	}

	if err != nil {
		release()
		return nil, fmt.Errorf("check the project's box: %w", err)
	}

	if !current {
		if err := b.start(ctx); err != nil {
			release()
			return nil, fmt.Errorf("prepare the project's box: %w", err)
		}
	}

	b.inside++

	return release, nil
}

// leave fails while anything of the tree may still run. The last agent stops the container, which also ends what
// lost its mark; so does force, because a box at its process limit admits no search for the mark.
func (b *box) leave(ctx context.Context, mark string, force bool) error {
	b.turn <- struct{}{}
	defer func() { <-b.turn }()

	end := func() error { return b.docker.stop(ctx, b.containerID) }
	if b.inside > 1 && !force {
		end = func() error { return b.endTree(ctx, mark) }
	}

	if err := end(); err != nil {
		running, runningErr := b.running(ctx)
		if runningErr != nil || running {
			return err
		}
	}

	b.inside--

	return nil
}

func (b *box) stale() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	for _, mount := range b.mounts {
		if mount.replaced() {
			return true
		}
	}

	return false
}

// endTree succeeds only when both users looked for the mark and found nothing.
func (b *box) endTree(ctx context.Context, mark string) error {
	uid := strconv.Itoa(os.Getuid())
	gid := strconv.Itoa(os.Getgid())

	_, err := b.docker.finish(ctx,
		"exec", "--user=0:0", b.containerID, "sh", "-c", endTreeScript, "end_tree", treeMark+"="+mark, uid, gid)

	return err
}

// unchanged reports whether the container still runs from the start whose mounts were compared.
func (b *box) unchanged(ctx context.Context) (bool, error) {
	pid, err := b.docker.call(ctx, "inspect", "--format", boxPID, b.containerID)
	if err != nil {
		running, runningErr := b.running(ctx)
		if runningErr != nil || running {
			return false, errors.Join(err, runningErr)
		}

		return false, nil
	}

	return pid == b.pid, nil
}

func (b *box) running(ctx context.Context) (bool, error) {
	id, err := b.docker.finish(ctx, "ps", "--quiet", "--filter", boxHomeFilter(b.home), "--filter", "id="+b.containerID)

	return id != "", err
}
