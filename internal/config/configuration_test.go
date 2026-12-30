package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadUnifiedConfig_RevisionNamesTheBytesOnDisk(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.yaml")
	document := []byte("# original layout\nprojects_root: '/projects'\n")
	require.NoError(t, os.WriteFile(path, document, 0o600))
	cfg, err := LoadUnifiedConfig(path, nil)
	require.NoError(t, err)
	assert.Equal(t, RevisionOf(document), cfg.Revision)
}

func TestReferableNames_LeavesOutValuesAndUnusableNames(t *testing.T) {
	t.Parallel()
	value := strings.Repeat("ab", 8) + "=="
	secrets := Secrets{
		"USABLE":                              strings.Repeat("usable", 3),
		"SHORT":                               strings.Repeat("x", 3),
		"SOURCE":                              value,
		value:                                 strings.Repeat("other", 3),
		strings.Repeat("usable", 3) + "_NAME": strings.Repeat("another", 3),
	}
	assert.Equal(t, []string{"SOURCE", "USABLE"}, secrets.ReferableNames())
}

func TestBoxSecret_RefusalSaysNothingAboutItsValue(t *testing.T) {
	t.Parallel()
	shared := strings.Repeat("shared", 3)
	cfg := UnifiedConfig{Providers: map[string]ProviderEntry{"main": {APIKey: shared}}}
	var reasons []string
	for _, value := range []string{strings.Repeat("x", 3), strings.Repeat("ab", 8) + "\n", shared} {
		err := cfg.checkBoxSecret("ENTRY", value)
		require.Error(t, err)
		reasons = append(reasons, err.Error())
	}
	assert.Equal(t, reasons[0], reasons[1])
	assert.Equal(t, reasons[0], reasons[2])
}
