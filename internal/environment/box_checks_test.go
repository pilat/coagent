package environment

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoxChecks_BoundAnUnresponsiveDocker(t *testing.T) {
	f := newBoxFixture(t)
	f.box.docker.checkTimeout = time.Second
	releasePS := holdBoxCall(t, f, "hold-ps")
	defer releasePS()
	releaseImage := holdBoxCall(t, f, "hold-image")
	defer releaseImage()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	checks := map[string]func() error{
		"objects": func() error { return f.box.checkObjects(ctx) },
		"container": func() error {
			_, err := f.box.docker.hasContainer(ctx, f.box.name, boxHomeFilter(f.box.home))
			return err
		},
		"image": func() error { return f.box.docker.loadImage(ctx, f.box.image) },
	}
	type result struct {
		name string
		err  error
	}

	answers := make(chan result, len(checks))
	for name, check := range checks {
		go func() { answers <- result{name: name, err: check()} }()
	}

	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	finished := make(map[string]bool)
	for len(finished) < len(checks) {
		select {
		case answer := <-answers:
			require.Error(t, answer.err, answer.name)
			finished[answer.name] = true
		case <-deadline.C:
			for name := range checks {
				assert.True(t, finished[name], "%s did not stop within the Docker timeout", name)
			}

			return
		}
	}
}
