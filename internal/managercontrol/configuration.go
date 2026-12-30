package managercontrol

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/controllerapi"
)

func (c *controller) Configuration(context.Context) (*controllerapi.ConfigurationInfo, error) {
	current, err := c.app.configuration.Configuration()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", controllerapi.ErrConfigurationUnreadable, err)
	}

	info := &controllerapi.ConfigurationInfo{
		Revision:       current.Revision,
		Saved:          settingsInfo(current.Saved),
		Problem:        current.Problem,
		InUse:          settingsInfo(current.InUse),
		RestartPending: current.RestartPending,
		Pending:        differenceInfo(current.Pending),
		RolledBack:     current.RolledBack,
		Refused:        differenceInfo(current.Refused),
		SecretNames:    current.SecretNames,
	}

	return info, nil
}

func (c *controller) ChangeConfiguration(
	ctx context.Context,
	revision string,
	change controllerapi.ConfigurationChange,
) (string, error) {
	edit := configapply.Change{
		BoxImage:        change.NewBoxImage,
		PutBoxSecret:    (*configapply.BoxSecret)(change.PutBoxSecret),
		RemoveBoxSecret: change.RemoveBoxSecret,
	}

	saved, err := c.app.configuration.Save(ctx, revision, edit)
	if err != nil {
		return "", configurationRefusal(err)
	}

	return saved, nil
}

func (c *controller) ApplyConfiguration(ctx context.Context, revision string) error {
	if err := c.app.configuration.Apply(ctx, revision); err != nil {
		return configurationRefusal(err)
	}

	return nil
}

func (c *controller) DiscardConfiguration(ctx context.Context, revision string) (string, error) {
	restored, err := c.app.configuration.Discard(ctx, revision)
	if err != nil {
		return "", configurationRefusal(err)
	}

	return restored, nil
}

// Validation refusals stay beside their field; only retryable states need a distinct wire code.
func configurationRefusal(err error) error {
	if errors.Is(err, configapply.ErrStale) {
		return fmt.Errorf("%w: %w", controllerapi.ErrConfigurationChanged, err)
	}

	if _, ok := errors.AsType[configapply.UnreadableError](err); ok {
		return fmt.Errorf("%w: %w", controllerapi.ErrConfigurationUnreadable, err)
	}

	return err
}

func settingsInfo(settings *configapply.Settings) *controllerapi.ConfigurationSettings {
	if settings == nil {
		return nil
	}

	info := &controllerapi.ConfigurationSettings{
		NewBoxImage: settings.BoxImage,
	}
	for _, secret := range settings.BoxSecrets {
		info.BoxSecrets = append(info.BoxSecrets, controllerapi.SecretInfo(secret))
	}

	return info
}

func differenceInfo(differences []configapply.Difference) []controllerapi.ConfigurationDifference {
	info := make([]controllerapi.ConfigurationDifference, 0, len(differences))
	for _, difference := range differences {
		info = append(info, controllerapi.ConfigurationDifference{
			Kind:   controllerapi.DifferenceKind(difference.Kind),
			Name:   difference.Name,
			Change: controllerapi.DifferenceChange(difference.Change),
		})
	}

	return info
}
