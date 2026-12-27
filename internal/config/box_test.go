package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBox_ImageName(t *testing.T) {
	for _, input := range []string{"", "box:\n", "box: {}\n", "box: {image: ''}\n"} {
		cfg, err := ParseAndResolve([]byte(input), nil)
		require.NoError(t, err)
		assert.Equal(t, "buildpack-deps:noble-scm", cfg.Box.ImageName())
	}

	cfg, err := ParseAndResolve([]byte("box: {image: registry.invalid/tools:v2}\n"), nil)
	require.NoError(t, err)
	assert.Equal(t, "registry.invalid/tools:v2", cfg.Box.ImageName())
	encoded, err := MarshalUnifiedConfig(cfg)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), "image: registry.invalid/tools:v2")
	for _, image := range []string{"-option", "with space", "with\ttab", "with\nnewline", "trailing ", " leading", "non\u00a0breaking", "with\x00control"} {
		cfg := &UnifiedConfig{Box: BoxConfig{Image: image}}
		require.ErrorContains(t, cfg.validate(), "box.image must not start with '-' or contain whitespace", image)
	}

	_, err = ParseAndResolve([]byte("box: {unknown: value}\n"), nil)
	require.ErrorContains(t, err, "field unknown not found")
}
