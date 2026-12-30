package config

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"

	"github.com/pilat/coagent/internal/coagenthome"
)

// MinSecretValueLen keeps global redaction from rewriting ordinary short words.
const MinSecretValueLen = 8

// secretRef matches a braced reference only: a bare $NAME form would mangle
// literal keys that contain '$'.
var secretRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// Credential names a configured secret sink, including an empty one.
type Credential struct {
	Field string
	Value string
	// Decoded holds a scalar's distinct loader value, such as a !!binary value.
	Decoded string
}

// Secrets holds credentials parsed from ~/.coagent/secrets. They are never
// exported into the process environment, so tool subprocesses cannot read them.
type Secrets map[string]string

// SecretsFilePath is where credentials live, beside the config.
func SecretsFilePath() (string, error) {
	path, err := coagenthome.Join(coagenthome.SecretsFileName)
	if err != nil {
		return "", fmt.Errorf("secrets file path: %w", err)
	}

	return path, nil
}

// LoadSecrets reads the default secrets file.
func LoadSecrets() (Secrets, error) {
	path, err := SecretsFilePath()
	if err != nil {
		return nil, err
	}

	return LoadSecretsFrom(path)
}

// LoadSecretsFrom reads a secrets file. A missing file yields an empty set; a
// malformed one is fatal, since silently losing every credential surfaces as
// unrelated "requires api_key" validation errors.
//
// This is the only door to the secrets file: godotenv is confined to this
// package so credentials cannot reach the process environment.
func LoadSecretsFrom(path string) (Secrets, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Secrets{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read secrets file %q: %w", path, err)
	}

	// Never wrap the parser's error: godotenv quotes the file around the fault.
	values, err := godotenv.UnmarshalBytes(data)
	if err != nil {
		return nil, fmt.Errorf("parse secrets file %q: %w", path, ErrInvalidSecrets)
	}

	return values, nil
}

// Environment overlays the real environment on top of the secrets, matching the
// precedence godotenv applied before secrets stopped reaching the environment.
func (s Secrets) Environment() map[string]string {
	merged := make(map[string]string, len(s))
	maps.Copy(merged, s)
	maps.Copy(merged, env.ToMap(os.Environ()))

	return merged
}

// ReferableNames lists, in name order, the entries that a ${VAR} reference can use. A value written where a name
// belongs must not be listed as one: an entry without a usable value is left out, and so is a name that holds a value.
func (s Secrets) ReferableNames() []string {
	values := SecretValues(s, nil)

	var names []string

	for _, name := range slices.Sorted(maps.Keys(s)) {
		if len(s[name]) < MinSecretValueLen || !boxSecretName.MatchString(name) || containsBoxValue(name, values) {
			continue
		}

		names = append(names, name)
	}

	return names
}

// resolveSecrets substitutes ${VAR} references in the fields allowed to carry a
// credential. Every other field stays literal — adding a sink is a code change
// by design.
func (c *UnifiedConfig) resolveSecrets(secrets Secrets) error {
	for name, provider := range c.Providers {
		apiKey, err := secrets.Expand(provider.APIKey)
		if err != nil {
			return fmt.Errorf("provider %q api_key: %w", name, err)
		}

		provider.APIKey = apiKey
		c.Providers[name] = provider
	}

	// Managers are parked, so a token that is no longer defined must not refuse the start.
	for i := range c.Managers {
		botToken, err := secrets.Expand(c.Managers[i].BotToken)
		if err != nil {
			botToken = ""
		}

		c.Managers[i].BotToken = botToken
	}

	if c.Tools.Search.APIKey != "" {
		apiKey, err := secrets.Expand(c.Tools.Search.APIKey)
		if err != nil {
			return fmt.Errorf("tools.search api_key: %w", err)
		}

		c.Tools.Search.APIKey = apiKey
	}

	return nil
}

// SecretValues collects credential values and resolved credential sinks for
// redaction, including inline literals but excluding short strings.
func SecretValues(secrets Secrets, unified *UnifiedConfig) []string {
	seen := make(map[string]struct{})

	var values []string

	add := func(v string) {
		if len(v) < MinSecretValueLen {
			return
		}

		if _, ok := seen[v]; ok {
			return
		}

		seen[v] = struct{}{}
		values = append(values, v)
	}

	for _, v := range secrets {
		add(v)
	}

	if unified == nil {
		return values
	}

	for _, provider := range unified.Providers {
		add(provider.APIKey)
	}

	for _, manager := range unified.Managers {
		add(manager.BotToken)
	}

	add(unified.Tools.Search.APIKey)

	return values
}

// OnlyReferences leaves operator-maintained references intact, including an empty value.
func OnlyReferences(value string) bool {
	return secretRef.ReplaceAllString(value, "") == ""
}

// Expand substitutes ${VAR} references from the secrets map. An undefined name is
// an error naming the variable — never its value.
func (s Secrets) Expand(value string) (string, error) {
	var missing []string

	expanded := secretRef.ReplaceAllStringFunc(value, func(match string) string {
		name := match[2 : len(match)-1]

		resolved, ok := s[name]
		if !ok {
			missing = append(missing, name)

			return match
		}

		return resolved
	})

	if len(missing) > 0 {
		return "", fmt.Errorf(
			"undefined %s: define it in ~/%s/%s",
			strings.Join(missing, ", "),
			coagenthome.DirName,
			coagenthome.SecretsFileName,
		)
	}

	return expanded, nil
}
