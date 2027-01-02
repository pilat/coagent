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

const (
	defaultBoxImage = "buildpack-deps:noble-scm"
	boxSecretsField = "box.secrets"
	maxBoxImage     = 512
)

var (
	boxSecretName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// A first "-" would make a name an option of ssh, and "*" would make it a pattern.
	boxSSHName    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	boxSecretHost = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

// BoxConfig selects the image, the secrets and the SSH names available to programs in every box.
type BoxConfig struct {
	Image   string              `yaml:"image,omitempty"`
	Secrets map[string][]string `yaml:"secrets,omitempty"`
	SSH     []string            `yaml:"ssh,omitempty"`
}

// BoxSecret is a resolved secret and the only hosts allowed to receive its value.
type BoxSecret struct {
	Name  string
	Value string
	Hosts []string
}

// ImageName returns the configured default image or the built-in default.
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
		label := boxSecretLabel(name, values)
		if err := c.CheckBoxSecret(name, secrets[name]); err != nil {
			return nil, fmt.Errorf("%s: %w", label, err)
		}

		hosts := c.Box.Secrets[name]
		if len(hosts) == 0 {
			return nil, fmt.Errorf("%s: at least one host is required", label)
		}

		for _, host := range hosts {
			if validBoxHost(host) {
				continue
			}

			if containsBoxValue(host, values) || containsBoxValue(fmt.Sprintf("%q", host), values) {
				return nil, fmt.Errorf("%s: a host is not a plain lower-case DNS name", label)
			}

			return nil, fmt.Errorf("%s: %q is not a plain lower-case DNS name", label, host)
		}

		resolved = append(resolved, BoxSecret{Name: name, Value: secrets[name], Hosts: hosts})
	}

	return resolved, nil
}

// CheckBoxSecret applies the same name and value eligibility used when a box starts.
func (c *UnifiedConfig) CheckBoxSecret(name, value string) error {
	switch {
	case !boxSecretName.MatchString(name):
		return errors.New("name is not an environment variable name")
	case ReservedInBox(name):
		return errors.New("name is reserved for the box")
	case value == "":
		return errors.New("name is not defined in the secrets file")
	case len(value) < MinSecretValueLen,
		strings.ContainsFunc(value, unicode.IsControl),
		slices.Contains(SecretValues(nil, c), value):
		// The text reaches API clients, so it must not say what is true of the value.
		return errors.New("its value cannot be used in boxes: docs/box.md lists what a value must be")
	}

	return nil
}

// CheckProviderSecret applies the eligibility used for a chosen provider key without repeating a pasted value.
func (c *UnifiedConfig) CheckProviderSecret(name string, secrets Secrets) error {
	if _, ok := ReferenceName("${" + name + "}"); !ok {
		return errors.New("the key of a provider is the name of an entry of the secrets file")
	}

	value := secrets[name]
	if len(value) < MinSecretValueLen || strings.ContainsFunc(value, unicode.IsControl) {
		return errors.New("this name has no value that can be used by a provider in the secrets file")
	}

	for boxName := range c.Box.Secrets {
		if secrets[boxName] == value {
			return errors.New("this key is used in the boxes; choose another name")
		}
	}

	return nil
}

// CheckBoxImage refuses what Docker could read as an option or as more than one name; empty is the default image.
func CheckBoxImage(image string) error {
	if len(image) > maxBoxImage {
		return fmt.Errorf("must not be longer than %d bytes", maxBoxImage)
	}

	if strings.HasPrefix(image, "-") || strings.ContainsFunc(image, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) {
		return errors.New("must not start with '-' or contain whitespace")
	}

	return nil
}

func containsBoxValue(text string, values []string) bool {
	return slices.ContainsFunc(values, func(value string) bool {
		return strings.Contains(text, value)
	})
}

func boxSecretLabel(name string, values []string) string {
	if containsBoxValue(name, values) {
		return boxSecretsField
	}

	return boxSecretsField + "." + name
}

func validBoxHost(host string) bool {
	return len(host) <= 253 && boxSecretHost.MatchString(host)
}

func (c *UnifiedConfig) validateBox() error {
	if err := CheckBoxImage(c.Box.Image); err != nil {
		return fmt.Errorf("box.image %w", err)
	}

	for _, name := range c.Box.SSH {
		if !boxSSHName.MatchString(name) {
			return fmt.Errorf("box.ssh: %q is not a plain name as typed after ssh: no user, port or pattern", name)
		}
	}

	return nil
}
