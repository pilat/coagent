package environment

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoxFit_BoundsTheFirstLookupForEveryCaller(t *testing.T) {
	for _, caller := range []string{"create", "replace", "run"} {
		t.Run(caller, func(t *testing.T) {
			f := newBoxFixture(t)
			if caller == "replace" {
				require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))
			}

			f.box.docker.checkTimeout = time.Second
			release := holdBoxCall(t, f, "hold-fit")
			defer release()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			finished := make(chan error, 1)
			go func() {
				switch caller {
				case "create":
					finished <- f.service.CreateBox(ctx, 7, f.folder)
				case "replace":
					finished <- f.service.ReplaceBox(ctx, 7, f.folder)
				case "run":
					leave, err := f.box.enter(ctx)
					if leave != nil {
						leave()
					}

					finished <- err
				}
			}()
			f.waitCall(t, "ps", containerState)
			select {
			case err := <-finished:
				require.Error(t, err)
				assert.Zero(t, f.box.inside)
			case <-time.After(3 * time.Second):
				t.Error("the first container lookup outlived the Docker check timeout")
				release()
				cancel()
				select {
				case err := <-finished:
					if err != nil {
						t.Logf("the caller stopped after releasing Docker: %v", err)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("the caller did not finish after releasing Docker")
				}
			}
		})
	}
}

func TestCreateBox_CreationCanOutliveTheCheckTimeout(t *testing.T) {
	f := newBoxFixture(t)
	f.box.docker.checkTimeout = time.Second
	release := holdBoxCall(t, f, "hold-create")
	defer release()
	finished := make(chan error, 1)
	go func() { finished <- f.service.CreateBox(t.Context(), 7, f.folder) }()
	f.waitCall(t, "create", "")
	select {
	case err := <-finished:
		t.Fatalf("creation ended while its Docker call was held: %v", err)
	case <-time.After(2 * f.box.docker.checkTimeout):
	}

	release()
	select {
	case err := <-finished:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("creation did not finish after releasing Docker")
	}
}
