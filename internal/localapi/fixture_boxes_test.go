package localapi

import (
	"context"

	"github.com/pilat/coagent/internal/config"
)

func (*apiBackend) StopBox(context.Context, int64, string) error { return nil }

func (*apiBackend) RemoveBox(context.Context, int64, string, bool) error { return nil }

func (*apiBackend) ReplaceBox(context.Context, int64, string) error { return nil }

func (*apiBackend) CheckModels(context.Context, *config.Config) error { return nil }

func (*apiBackend) ProviderModels(context.Context, config.ProviderEntry) ([]string, error) {
	return nil, nil
}
