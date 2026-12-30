package configapply

import (
	"errors"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configops"
)

// Configuration is what config.yaml says now beside what the running server uses. It holds no secret's value.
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
	RolledBack  bool
	Refused     []Difference
	SecretNames []string
}

// Settings are the parts of a configuration that a client can show and change.
type Settings struct {
	BoxImage   string
	BoxSecrets []BoxSecret
}

// BoxSecret is a secret of the boxes without its value.
type BoxSecret struct {
	Name  string
	Hosts []string
}

// UnreadableError distinguishes inaccessible configuration files from readable, invalid content.
type UnreadableError string

// Error returns the fixed refusal for unreadable files.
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
		return Configuration{}, UnreadableError(unreadableText)
	}

	booted, bootedErr := a.ops.ReadCopy(configops.CopyBooted)

	refused, refusedErr := a.ops.ReadCopy(configops.CopyRefused)
	if slices.ContainsFunc([]error{bootedErr, refusedErr}, sourceUnreadable) {
		return Configuration{}, UnreadableError(unreadableText)
	}

	mask := a.mask(secrets, document, booted, refused)
	current := Configuration{
		Revision:       config.RevisionOf(document),
		RestartPending: !a.isBooted(config.RevisionOf(document)),
	}

	for _, name := range secrets.ReferableNames() {
		if masked := mask(name); masked == name {
			current.SecretNames = append(current.SecretNames, masked)
		}
	}

	var saved *config.UnifiedConfig
	if err == nil {
		saved, err = a.valid(document)
	}

	if errors.Is(err, config.ErrInvalidSecrets) {
		current.Problem = invalidSecretsText
	} else if err != nil {
		current.Problem = a.maskCurrent(err.Error(), document, booted, refused)
		if current.Problem == unreadableText {
			current.SecretNames = nil

			return current, nil
		}
	} else {
		settings := settingsOf(saved, mask)
		current.Saved = &settings
	}

	used := parsedOrNil(booted)
	if used == nil || !a.isBooted(config.RevisionOf(booted)) {
		return current, nil
	}

	settings := settingsOf(used, mask)
	current.InUse = &settings
	current.RolledBack, current.Refused = a.refused(used, refused, mask)

	if saved != nil {
		current.Pending = differences(used, saved, mask)
		current.RestartPending = len(current.Pending) > 0
	}

	return current, nil
}

// Mask hides known values, or returns a fixed refusal when a source cannot be read.
func (a *Service) Mask(text string) string {
	return a.maskCurrent(text)
}

func (a *Service) maskCurrent(text string, documents ...[]byte) string {
	if a.ops == nil {
		return a.mask(nil, documents...)(text)
	}

	document, documentErr := a.ops.ReadDocument()
	secrets, secretsErr := a.ops.Secrets()
	booted, bootedErr := a.ops.ReadCopy(configops.CopyBooted)

	refused, refusedErr := a.ops.ReadCopy(configops.CopyRefused)
	if slices.ContainsFunc([]error{documentErr, secretsErr, bootedErr, refusedErr}, sourceUnreadable) {
		return unreadableText
	}

	documents = append(documents, document, booted, refused)

	return a.mask(secrets, documents...)(text)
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

// refused names what the last failed start took out of the file, if this start followed one.
func (a *Service) refused(used *config.UnifiedConfig, document []byte, mask func(string) string) (bool, []Difference) {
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

	return true, differences(used, wanted, mask)
}

// mask hides every credential known from the start, from these documents and from the secrets file as it is now.
func (a *Service) mask(secrets config.Secrets, documents ...[]byte) func(string) string {
	incomplete := false
	hidden := make(map[string]string)
	sources := make([]map[string]string, 0, len(documents)+1)
	sources = append(sources, secrets)

	for _, document := range documents {
		_, inFile := a.hide(string(document))

		credentials, complete := config.ReadCredentials(document)
		incomplete = incomplete || !complete

		for _, credential := range credentials {
			for _, value := range []string{credential.Value, credential.Decoded} {
				if !config.OnlyReferences(value) {
					inFile[value] = value
				}

				expanded, err := secrets.Expand(value)
				if err == nil && !config.OnlyReferences(expanded) {
					hidden[expanded] = expanded
				}
			}
		}

		sources = append(sources, inFile)
	}

	for _, values := range sources {
		for _, value := range values {
			if value != "" {
				hidden[value] = value
			}
		}
	}

	return func(text string) string {
		text = a.maskRefusal(text, hidden, true)

		if incomplete {
			text = maskQuotedRefusal(text)
		}

		return text
	}
}

func (a *Service) isBooted(revision string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return revision == a.booted
}
