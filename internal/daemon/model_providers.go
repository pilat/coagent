package daemon

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llm"
)

// CheckModels resolves the models of a configuration that is not in use yet.
// The operator reads the refusal, so an error prefix would show.
func (*Service) CheckModels(ctx context.Context, candidate *config.Config) error {
	if err := llm.CheckCatalog(ctx, candidate); err != nil {
		return fmt.Errorf("%w", err)
	}

	return nil
}

// ProviderModels asks a provider for its models; the provider need not be configured.
func (*Service) ProviderModels(ctx context.Context, provider config.ProviderEntry) ([]string, error) {
	models, err := llm.ListProviderModels(ctx, provider)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}

	return models, nil
}
