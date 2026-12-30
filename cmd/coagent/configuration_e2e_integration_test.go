//go:build integration && linux

package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/coagenthome"
)

func TestHarnessE2E_AppliesASavedConfiguration(t *testing.T) {
	f := newProcessFixture(t)
	f.start(t)
	control := filepath.Join(f.home, coagenthome.DirName, coagenthome.SocketFileName)
	boot, ok := tryStatus(control)
	require.True(t, ok)
	require.NotEmpty(t, boot.GetBootId())
	configuration := coagentv1connect.NewConfigurationServiceClient(f.client)
	before, err := configuration.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)
	require.NotNil(t, before.GetSaved())
	require.NotNil(t, before.GetInUse())
	require.False(t, before.GetRestartPending())
	image := "fixture/box:next"
	saved, err := configuration.ChangeConfiguration(t.Context(), &coagentv1.ChangeConfigurationRequest{
		Revision: before.GetRevision(),
		Change:   &coagentv1.ChangeConfigurationRequest_DefaultBoxImage{DefaultBoxImage: image},
	})
	require.NoError(t, err)
	pending, err := configuration.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)
	require.Equal(t, image, pending.GetSaved().GetDefaultBoxImage())
	require.Equal(t, before.GetInUse().GetDefaultBoxImage(), pending.GetInUse().GetDefaultBoxImage())
	require.True(t, pending.GetRestartPending())
	unchanged, ok := tryStatus(control)
	require.True(t, ok)
	require.Equal(t, boot.GetBootId(), unchanged.GetBootId(), "saving must not restart the server")
	_, err = configuration.ApplyConfiguration(t.Context(), &coagentv1.ApplyConfigurationRequest{
		Revision: saved.GetRevision(),
	})
	require.NoError(t, err)
	waitForConfigurationRestart(t, f, boot.GetBootId())
	assertAppliedImage(t, f, image)
}

func waitForConfigurationRestart(t *testing.T, f *processFixture, previous string) {
	t.Helper()
	control := filepath.Join(f.home, coagenthome.DirName, coagenthome.SocketFileName)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-f.daemon.done:
			t.Fatalf("server exited during configuration restart: %v; %s", f.daemon.err, f.logs.String())
		case <-ctx.Done():
			t.Fatalf("server did not finish configuration restart: %v; %s", ctx.Err(), f.logs.String())
		case <-tick.C:
			status, ok := tryStatus(control)
			if ok && status.GetBootId() != "" && status.GetBootId() != previous {
				return
			}
		}
	}
}

func assertAppliedImage(t *testing.T, f *processFixture, image string) {
	t.Helper()
	discovery := coagentv1connect.NewDiscoveryServiceClient(f.client)
	boxes, err := discovery.ListBoxes(t.Context(), &coagentv1.ListBoxesRequest{})
	require.NoError(t, err)
	require.Equal(t, image, boxes.GetDefaultBoxImage())
	configuration := coagentv1connect.NewConfigurationServiceClient(f.client)
	after, err := configuration.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)
	require.Equal(t, image, after.GetSaved().GetDefaultBoxImage())
	require.Equal(t, image, after.GetInUse().GetDefaultBoxImage())
	require.False(t, after.GetRestartPending())
	require.Empty(t, after.GetPending())
	require.False(t, after.GetRolledBack())
}
