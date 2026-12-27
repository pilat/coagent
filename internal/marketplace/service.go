package marketplace

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/logger"
)

const (
	defaultMarketplaceTTL = 30 * time.Minute

	// A failed resolve is remembered on a much shorter clock than a success: long
	// enough that a dead remote costs one git timeout per window, short enough to recover.
	failedMarketplaceTTL = 1 * time.Minute
)

// Service resolves and caches marketplace plugin sources.
type Service struct {
	marketplaces []config.MarketplaceEntry
	mu           sync.Mutex
	entries      map[string]*marketplaceCacheEntry
	keyLocks     sync.Map // map[url]chan struct{}; refreshes hold no shared mutex.
	ttl          time.Duration
	resolver     repositoryResolver
	now          func() time.Time // injectable clock for testing
}

// New creates a cache backed by git with a default TTL.
func New(gitClient git.Client, marketplaces []config.MarketplaceEntry) *Service {
	service := newService(newRepoResolver(gitClient), defaultMarketplaceTTL)
	service.marketplaces = marketplaces

	return service
}

func newRepoResolver(gitClient git.Client) repositoryResolver {
	return func(ctx context.Context, url string) (string, error) {
		owner, repo, err := parseGitHubURL(url)
		if err != nil {
			return "", err
		}

		cacheDir, err := cacheDir(owner, repo)
		if err != nil {
			return "", err
		}

		repoURL := "https://github.com/" + owner + "/" + repo

		if gitClient.IsCloned(ctx, cacheDir) {
			if err := gitClient.Pull(ctx, cacheDir); err != nil {
				logger.Named("marketplace").Warn("marketplace_pull_failed", zap.String("url", url), zap.Error(err))

				recoverMarketplace(ctx, gitClient, repoURL, cacheDir)
			}

			return cacheDir, nil
		}

		if err := ctx.Err(); err != nil {
			return "", fmt.Errorf("checking cached repository: %w", err)
		}

		// A leftover dir that rev-parse rejects (half-removed, corrupted) would
		// make Clone fail with ErrDestinationExists forever; replace it.
		if _, err := os.Stat(cacheDir); err == nil {
			logger.Named("marketplace").Debug("marketplace_stale_dir_removed", zap.String("path", cacheDir))

			if err := os.RemoveAll(cacheDir); err != nil {
				return "", fmt.Errorf("removing unusable cache dir: %w", err)
			}
		}

		if err := gitClient.Clone(ctx, repoURL, cacheDir); err != nil {
			return "", fmt.Errorf("cloning repository: %w", err)
		}

		return cacheDir, nil
	}
}

// newService is the internal constructor for testing.
func newService(resolver repositoryResolver, ttl time.Duration) *Service {
	return &Service{
		entries:  make(map[string]*marketplaceCacheEntry),
		ttl:      ttl,
		resolver: resolver,
		now:      time.Now,
	}
}

// Resolution is serialized per URL so one blocked remote cannot stall other entries.
func (c *Service) resolve(
	ctx context.Context,
	entry config.MarketplaceEntry,
) ([]sourceDir, []sourceDir, error) {
	if res, ok := c.lookup(entry); ok {
		return res.skills, res.agents, res.err
	}

	unlock, err := c.lockURL(ctx, entry.URL)
	if err != nil {
		return nil, nil, err
	}

	defer unlock()

	// Re-check: another goroutine may have resolved this URL while we waited.
	if res, ok := c.lookup(entry); ok {
		return res.skills, res.agents, res.err
	}

	cached, err := c.scan(ctx, entry)
	if err != nil {
		if ctx.Err() == nil {
			c.store(entry.URL, &marketplaceCacheEntry{err: err, lastPull: c.now()})
		}

		return nil, nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, nil, fmt.Errorf("refresh marketplace: %w", err)
	}

	c.store(entry.URL, cached)

	skills, agents := filterByPlugins(cached, entry.Plugins)

	return skills, agents, nil
}

// scan produces the entry to store, reusing a still-fresh repo path so a second
// config entry for the same URL only scans its missing plugins instead of re-cloning.
func (c *Service) scan(
	ctx context.Context,
	entry config.MarketplaceEntry,
) (*marketplaceCacheEntry, error) {
	cached, ok := c.reusable(entry.URL)
	if !ok {
		repoPath, err := c.resolver(ctx, entry.URL)
		if err != nil {
			return nil, fmt.Errorf("resolving repository %s: %w", entry.URL, err)
		}

		cached = &marketplaceCacheEntry{
			repoPath: repoPath,
			scanned:  make(map[string]struct{}, len(entry.Plugins)),
			lastPull: c.now(),
		}
	}

	for _, pluginName := range entry.Plugins {
		if _, done := cached.scanned[pluginName]; done {
			continue
		}

		cached.scanned[pluginName] = struct{}{}

		skills, agents, pluginErr := processPlugin(cached.repoPath, pluginName)
		if pluginErr != nil {
			logger.Named("marketplace").Warn("processing_plugin_failed",
				zap.String("url", entry.URL), zap.String("plugin", pluginName), zap.Error(pluginErr))

			continue
		}

		cached.skills = append(cached.skills, skills...)
		cached.agents = append(cached.agents, agents...)
	}

	return cached, nil
}

// lookup returns a fresh entry's answer under mu, or ok=false when work is needed.
func (c *Service) lookup(entry config.MarketplaceEntry) (cacheResult, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	cached, ok := c.entries[entry.URL]
	if !ok || c.now().Sub(cached.lastPull) >= c.ttlFor(cached) {
		return cacheResult{}, false
	}

	if cached.err != nil {
		return cacheResult{err: cached.err}, true
	}

	if !cached.covers(entry.Plugins) {
		return cacheResult{}, false
	}

	skills, agents := filterByPlugins(cached, entry.Plugins)

	return cacheResult{skills: skills, agents: agents}, true
}

// reusable returns a mutable copy of a fresh successful entry for the URL.
func (c *Service) reusable(url string) (*marketplaceCacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	cached, ok := c.entries[url]
	if !ok || cached.err != nil || c.now().Sub(cached.lastPull) >= c.ttl {
		return nil, false
	}

	return cached.clone(), true
}

// ttlFor keeps the negative TTL from outliving a short success TTL in tests.
func (c *Service) ttlFor(cached *marketplaceCacheEntry) time.Duration {
	if cached.err != nil {
		return min(c.ttl, failedMarketplaceTTL)
	}

	return c.ttl
}

func (c *Service) store(url string, cached *marketplaceCacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.entries[url] = cached
}

// lockURL serializes resolves of the same URL without holding mu across the git op.
func (c *Service) lockURL(ctx context.Context, url string) (func(), error) {
	actual, _ := c.keyLocks.LoadOrStore(url, make(chan struct{}, 1))
	lock, _ := actual.(chan struct{})

	select {
	case lock <- struct{}{}:
		return func() { <-lock }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
