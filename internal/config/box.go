package config

import (
	"errors"
	"strings"
	"unicode"
)

const defaultBoxImage = "buildpack-deps:noble-scm"

// BoxConfig selects the image used to create project boxes.
type BoxConfig struct {
	Image string `yaml:"image,omitempty"`
}

// ImageName returns the configured image or the default for new boxes.
func (c BoxConfig) ImageName() string {
	if c.Image == "" {
		return defaultBoxImage
	}

	return c.Image
}

func (c *UnifiedConfig) validateBox() error {
	image := c.Box.Image
	if strings.HasPrefix(image, "-") || strings.ContainsFunc(image, unicode.IsSpace) {
		return errors.New("box.image must not start with '-' or contain whitespace")
	}

	return nil
}
