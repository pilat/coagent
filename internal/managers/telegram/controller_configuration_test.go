package telegram

import (
	"context"
	"errors"

	"github.com/pilat/coagent/internal/controllerapi"
)

func (*fakeController) CreateBox(context.Context, string, string, bool) error {
	return errors.New("not used by the manager")
}

func (*fakeController) StopBox(context.Context, string, string) error {
	return errors.New("not used by the manager")
}

func (*fakeController) RemoveBox(context.Context, string, string, bool) error {
	return errors.New("not used by the manager")
}

func (*fakeController) Configuration(context.Context) (*controllerapi.ConfigurationInfo, error) {
	return nil, errors.New("not used by the manager")
}

func (*fakeController) ChangeConfiguration(context.Context, string, controllerapi.ConfigurationChange) (string, error) {
	return "", errors.New("not used by the manager")
}

func (*fakeController) ApplyConfiguration(context.Context, string) error {
	return errors.New("not used by the manager")
}

func (*fakeController) DiscardConfiguration(context.Context, string) (string, error) {
	return "", errors.New("not used by the manager")
}

func (*fakeController) ListProviderModels(context.Context, controllerapi.ProviderInfo) ([]string, error) {
	return nil, errors.New("not used by the manager")
}
