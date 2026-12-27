package marketplace

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

type cancelledPullGit struct {
	*recoveryGitClient
	cancel context.CancelFunc
	pulls  int
}

func TestService_ACancelledPullIsNotFresh(t *testing.T) {
	client, cacheDir, entry := cancelledContextRepository(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	git := &cancelledPullGit{
		recoveryGitClient: client,
		cancel:            cancel,
	}
	cache := New(git, nil)
	_, _, err := cache.resolve(ctx, entry)
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, cache.entries)
	skills, agents, err := cache.resolve(t.Context(), entry)
	require.NoError(t, err)
	assert.Len(t, skills, 1)
	assert.Len(t, agents, 1)
	assert.Equal(t, 2, git.pulls)
	_, err = os.Stat(filepath.Join(cacheDir, "plugin-a"))
	require.NoError(t, err)
}

func TestService_AWaiterLeavesWhenItsContextEnds(t *testing.T) {
	t.Parallel()
	repo := createCacheTestRepo(t, "plugin-a")
	entered := make(chan struct{})
	release := make(chan struct{})
	first := make(chan error, 1)
	cache := newService(func(ctx context.Context, url string) (string, error) {
		close(entered)
		select {
		case <-release:
			return repo, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}, time.Minute)
	entry := config.MarketplaceEntry{
		URL:     "github.com/owner/repo",
		Plugins: []string{"plugin-a"},
	}
	go func() {
		_, _, err := cache.resolve(t.Context(), entry)
		first <- err
	}()
	<-entered
	ctx, cancel := context.WithCancel(t.Context())
	second := make(chan error, 1)
	go func() {
		_, _, err := cache.resolve(ctx, entry)
		second <- err
	}()
	cancel()
	select {
	case err := <-second:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		close(release)
		t.Fatal("cancelled waiter stayed behind the refresh")
	}
	assert.Empty(t, cache.entries)
	close(release)
	require.NoError(t, <-first)
	skills, _, err := cache.resolve(t.Context(), entry)
	require.NoError(t, err)
	assert.Len(t, skills, 1)
}

func (g *cancelledPullGit) Pull(ctx context.Context, repoPath string) error {
	g.pulls++
	if g.pulls == 1 {
		g.cancel()
		return ctx.Err()
	}
	return nil
}
