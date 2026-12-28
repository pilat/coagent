package config

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const defaultBoxImage = "buildpack-deps:noble-scm"

var (
	boxSecretName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	boxSecretHost = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

// BoxConfig selects the image and the secrets available to programs in every box.
type BoxConfig struct {
	Image   string              `yaml:"image,omitempty"`
	Secrets map[string][]string `yaml:"secrets,omitempty"`
}

// BoxSecret is a resolved secret and the only hosts allowed to receive its value.
type BoxSecret struct {
	Name  string
	Value string
	Hosts []string
}

// ImageName returns the configured image or the default for new boxes.
func (c BoxConfig) ImageName() string {
	if c.Image == "" {
		return defaultBoxImage
	}

	return c.Image
}

// BoxSecrets resolves box.secrets in name order without putting values in errors.
func (c *UnifiedConfig) BoxSecrets(secrets Secrets) ([]BoxSecret, error) {
	resolved := make([]BoxSecret, 0, len(c.Box.Secrets))
	names := slices.Sorted(maps.Keys(c.Box.Secrets))
	values := SecretValues(secrets, c)

	for _, name := range names {
		if containsBoxValue(name, values) {
			return nil, errors.New("box.secrets: an entry name contains a registered value")
		}

		for _, host := range c.Box.Secrets[name] {
			if containsBoxValue(host, values) || containsBoxValue(fmt.Sprintf("%q", host), values) {
				return nil, fmt.Errorf("box.secrets.%s: a host contains a registered value", name)
			}
		}
	}

	for _, name := range names {
		if err := c.checkBoxSecret(name, secrets[name]); err != nil {
			return nil, fmt.Errorf("box.secrets.%s: %w", name, err)
		}

		hosts := c.Box.Secrets[name]
		if len(hosts) == 0 {
			return nil, fmt.Errorf("box.secrets.%s: at least one host is required", name)
		}

		for _, host := range hosts {
			if len(host) > 253 || !boxSecretHost.MatchString(host) {
				return nil, fmt.Errorf("box.secrets.%s: %q is not a plain lower-case DNS name", name, host)
			}
		}

		resolved = append(resolved, BoxSecret{Name: name, Value: secrets[name], Hosts: hosts})
	}

	return resolved, nil
}

func (c *UnifiedConfig) checkBoxSecret(name, value string) error {
	switch {
	case !boxSecretName.MatchString(name):
		return errors.New("name is not an environment variable name")
	case name == "PATH" || name == "HOME" || strings.HasPrefix(name, "GIT_CONFIG"):
		return errors.New("name is reserved for the box")
	case value == "":
		return errors.New("name is not defined in the secrets file")
	case len(value) < MinSecretValueLen:
		return errors.New("value is too short to be hidden from logs")
	case strings.ContainsFunc(value, unicode.IsControl):
		return errors.New("value holds a character that no request header may carry")
	case slices.Contains(SecretValues(nil, c), value):
		return errors.New("value is also a provider's, a manager's or web search's own key")
	}

	return nil
}

func containsBoxValue(text string, values []string) bool {
	return slices.ContainsFunc(values, func(value string) bool {
		return strings.Contains(text, value)
	})
}

func (c *UnifiedConfig) validateBox() error {
	image := c.Box.Image
	if strings.HasPrefix(image, "-") || strings.ContainsFunc(image, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) {
		return errors.New("box.image must not start with '-' or contain whitespace")
	}

	return nil
}
