package configapply

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configops"
)

// Provider holds provider settings without the key's value; nil fields keep their saved values in a change.
type Provider struct {
	Name      string
	Driver    string
	KeySecret *string
	BaseURL   *string
	SAFile    *string
	Catalog   *string
	KeyInFile bool
}

// Model holds the fields of a configured model that a client can change.
type Model struct {
	ID         string
	Provider   string
	Tags       []string
	TimeoutSec int
}

// ProviderEntry resolves an unsaved provider without writing it.
func (a *Service) ProviderEntry(change Provider) (config.ProviderEntry, error) {
	document, secrets, err := a.read()
	if err != nil {
		if errors.Is(err, config.ErrInvalidSecrets) {
			return config.ProviderEntry{}, errors.New(invalidSecretsText)
		}

		return config.ProviderEntry{}, UnreadableError(a.Mask(err.Error()))
	}

	current, err := config.ParseUnifiedConfig(document)
	if err != nil {
		return config.ProviderEntry{}, errors.New(a.Mask(err.Error()))
	}

	if err := change.checkKey(current, secrets); err != nil {
		return config.ProviderEntry{}, errors.New(a.Mask(err.Error()))
	}

	candidate, err := change.put(document)
	if err != nil {
		return config.ProviderEntry{}, errors.New(a.Mask(err.Error()))
	}

	parsed, err := config.ParseUnifiedConfig(candidate)
	if err != nil {
		return config.ProviderEntry{}, errors.New(a.Mask(err.Error()))
	}

	entry := parsed.Providers[change.Name]

	entry.APIKey, err = secrets.Expand(entry.APIKey)
	if err != nil {
		return config.ProviderEntry{}, errors.New(a.Mask(err.Error()))
	}

	return entry, nil
}

func checkCatalog(ctx context.Context, candidate []byte, secrets config.Secrets, check CatalogCheck) error {
	parsed, err := config.ParseAndResolve(candidate, secrets)
	if err != nil {
		return fmt.Errorf("resolve the candidate: %w", err)
	}

	return check(ctx, &config.Config{UnifiedConfig: parsed})
}

func providers(parsed *config.UnifiedConfig) []Provider {
	shown := make([]Provider, 0, len(parsed.Providers))
	for _, name := range slices.Sorted(maps.Keys(parsed.Providers)) {
		entry := parsed.Providers[name]

		provider := Provider{
			Name:    name,
			Driver:  entry.Driver,
			BaseURL: field(entry.BaseURL),
			SAFile:  field(entry.SAFile),
			Catalog: field(entry.Catalog),
		}
		if secret, ok := config.ReferenceName(entry.APIKey); ok {
			provider.KeySecret = &secret
		} else {
			provider.KeyInFile = entry.APIKey != ""
		}

		shown = append(shown, provider)
	}

	return shown
}

func models(parsed *config.UnifiedConfig) []Model {
	shown := make([]Model, 0, len(parsed.Models))
	for _, entry := range parsed.Models {
		shown = append(shown, Model{
			ID:         entry.ID,
			Provider:   entry.Provider,
			Tags:       slices.Clone(entry.Tags),
			TimeoutSec: entry.TimeoutSec,
		})
	}

	return shown
}

func (p Provider) put(document []byte) ([]byte, error) {
	edited, err := configops.PutProvider(document, configops.ProviderEdit{
		Name:      p.Name,
		Driver:    p.Driver,
		KeySecret: p.KeySecret,
		BaseURL:   p.BaseURL,
		SAFile:    p.SAFile,
		Catalog:   p.Catalog,
	})
	if err != nil {
		return nil, fmt.Errorf("put provider: %w", err)
	}

	return edited, nil
}

func (p Provider) checkKey(cfg *config.UnifiedConfig, secrets config.Secrets) error {
	if p.KeySecret == nil || *p.KeySecret == "" {
		return nil
	}

	if name, ok := config.ReferenceName(cfg.Providers[p.Name].APIKey); ok && name == *p.KeySecret {
		return nil
	}

	if err := cfg.CheckProviderSecret(*p.KeySecret, secrets); err != nil {
		return fmt.Errorf("provider key: %w", err)
	}

	return nil
}

func field(value string) *string {
	if value == "" {
		return nil
	}

	return &value
}
