package configapply

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configops"
)

// Configuration exposes selected saved and running settings, without a field for secrets-file values.
type Configuration struct {
	// Revision names the exact file the saved settings were read from.
	Revision string
	// Saved is nil when the file is not valid; Problem then says why.
	Saved   *Settings
	Problem string
	// InUse is nil when the server has no copy of the file it started with.
	InUse *Settings
	// RestartPending means the saved settings are not the ones in use.
	RestartPending bool
	Pending        []Difference
	// RolledBack means this start refused the last changes and went back; Refused names them.
	RolledBack       bool
	Refused          []Difference
	SecretNames      []string
	ProviderKeyNames []string
}

// Settings are the parts of a configuration that a client can show and change.
type Settings struct {
	BoxImage     string
	BoxSecrets   []BoxSecret
	BoxSSHNames  []string
	Providers    []Provider
	Models       []Model
	DefaultModel string
}

// BoxSecret is a secret of the boxes without its value.
type BoxSecret struct {
	Name  string
	Hosts []string
}

// UnreadableError distinguishes inaccessible configuration files from readable, invalid content.
type UnreadableError string

// Error returns the masked read failure.
func (e UnreadableError) Error() string { return string(e) }

// Booted records the file the server has loaded, by its revision, and keeps a copy of it for a later failed start.
func (a *Service) Booted(revision string, rolledBack bool) error {
	a.mu.Lock()
	a.booted = revision
	a.rolledBack = rolledBack
	a.mu.Unlock()

	if err := a.ops.KeepBooted(revision); err != nil {
		return errors.New(a.Mask("keep the booted configuration: " + err.Error()))
	}

	return nil
}

// Configuration reads and validates the file as the next start would. Readable invalid files remain an answer
// with a problem and the available in-use view.
func (a *Service) Configuration() (Configuration, error) {
	document, secrets, err := a.read()
	if err != nil && !errors.Is(err, config.ErrInvalidSecrets) {
		return Configuration{}, UnreadableError(a.Mask(err.Error()))
	}

	booted, _ := a.ops.ReadCopy(configops.CopyBooted)
	refused, _ := a.ops.ReadCopy(configops.CopyRefused)

	current := Configuration{
		Revision:       config.RevisionOf(document),
		RestartPending: !a.isBooted(config.RevisionOf(document)),
	}
	if err == nil {
		current.SecretNames, current.ProviderKeyNames = referableNames(document, secrets)
	}

	var saved *config.UnifiedConfig
	if err == nil {
		saved, err = a.valid(document)
	}

	if errors.Is(err, config.ErrInvalidSecrets) {
		current.Problem = invalidSecretsText
	} else if err != nil {
		current.Problem = a.Mask(err.Error())
	} else {
		settings := settingsOf(saved)
		current.Saved = &settings
	}

	used := parsedOrNil(booted)
	if used == nil || !a.isBooted(config.RevisionOf(booted)) {
		return current, nil
	}

	settings := settingsOf(used)
	current.InUse = &settings

	current.RolledBack, current.Refused = a.refused(used, refused)

	if saved != nil {
		current.Pending = differences(used, saved)
		current.RestartPending = len(current.Pending) > 0
	}

	return current, nil
}

func (a *Service) valid(document []byte) (*config.UnifiedConfig, error) {
	if _, verdict := a.ops.StageEdit(document); verdict.Failed() {
		return nil, errors.New(verdict.Reason())
	}

	parsed, err := config.ParseUnifiedConfig(document)
	if err != nil {
		return nil, fmt.Errorf("parse the file: %w", err)
	}

	return parsed, nil
}

func (a *Service) read() ([]byte, config.Secrets, error) {
	document, err := a.ops.ReadDocument()
	if err != nil {
		return nil, nil, fmt.Errorf("read current configuration: %w", err)
	}

	secrets, err := a.ops.Secrets()
	if err != nil {
		return document, secrets, fmt.Errorf("read the secrets file: %w", err)
	}

	return document, secrets, nil
}

// bootedDocument is nil unless the kept copy is the very file the server started with.
func (a *Service) bootedDocument() []byte {
	document, err := a.ops.ReadCopy(configops.CopyBooted)
	if err != nil || !a.isBooted(config.RevisionOf(document)) {
		return nil
	}

	return document
}

func parsedOrNil(document []byte) *config.UnifiedConfig {
	if document == nil {
		return nil
	}

	parsed, err := config.ParseUnifiedConfig(document)
	if err != nil {
		return nil
	}

	return parsed
}

func referableNames(document []byte, secrets config.Secrets) ([]string, []string) {
	cfg := parsedOrNil(document)
	if cfg == nil || cfg.ResolveSecrets(secrets) != nil {
		return nil, nil
	}

	names := slices.Sorted(maps.Keys(secrets))
	boxes := slices.DeleteFunc(slices.Clone(names), func(name string) bool {
		return cfg.CheckBoxSecret(name, secrets[name]) != nil
	})
	providers := slices.DeleteFunc(names, func(name string) bool {
		return cfg.CheckProviderSecret(name, secrets) != nil
	})

	return boxes, providers
}

// refused names what the last failed start took out of the file, if this start followed one.
func (a *Service) refused(
	used *config.UnifiedConfig,
	document []byte,
) (bool, []Difference) {
	a.mu.Lock()
	rolledBack := a.rolledBack
	a.mu.Unlock()

	if !rolledBack {
		return false, nil
	}

	wanted := parsedOrNil(document)
	if wanted == nil {
		return true, nil
	}

	return true, differences(used, wanted)
}

func (a *Service) isBooted(revision string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return revision == a.booted
}
