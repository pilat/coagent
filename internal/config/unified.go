package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/pilat/coagent/internal/coagenthome"
)

const (
	// DefaultUnifiedConfigFile is the default path for unified config.
	DefaultUnifiedConfigFile = "~/" + coagenthome.DirName + "/" + coagenthome.ConfigFileName

	driverAnthropic  = "anthropic"
	driverOpenAI     = "openai"
	driverOpenRouter = "openrouter"
	driverGoogleSA   = "google-sa"

	searchProviderTavily  = SearchProviderTavily
	searchProviderSearxng = SearchProviderSearxng

	defaultSearchMaxResults = 5
	minSearchMaxResults     = 1
	maxSearchMaxResults     = 10
)

var modelTagPattern = regexp.MustCompile(`^[a-z0-9_-]+$`)

// validDrivers is the set of supported provider drivers.
var validDrivers = map[string]bool{
	driverAnthropic:  true,
	driverOpenAI:     true,
	driverOpenRouter: true,
	driverGoogleSA:   true,
}

// ValidModelTag reports whether a user-defined model tag has stable syntax.
func ValidModelTag(tag string) bool { return modelTagPattern.MatchString(tag) }

// ExpandPath resolves a leading ~/ against the user's home directory. Config
// paths are written the way a human types them; everything downstream needs the
// absolute form.
func ExpandPath(path string) (string, error) {
	if !strings.HasPrefix(path, "~/") {
		return path, nil
	}

	homeDir, err := coagenthome.UserHome()
	if err != nil {
		return "", fmt.Errorf("getting home directory: %w", err)
	}

	return filepath.Join(homeDir, path[2:]), nil
}

// LoadUnifiedConfig reads the YAML config and resolves ${VAR} references from
// secrets. Only the credential-bearing fields accept a reference; see
// resolveSecrets.
func LoadUnifiedConfig(configPath string, secrets Secrets) (*UnifiedConfig, error) {
	data, err := readConfigFile(configPath)
	if err != nil {
		return nil, err
	}

	cfg, err := ParseAndResolve(data, secrets)
	if err != nil {
		return nil, err
	}

	cfg.Revision = RevisionOf(data)

	return cfg, nil
}

// RevisionOf is the SHA-256 of a configuration document, in hex.
func RevisionOf(document []byte) string {
	sum := sha256.Sum256(document)

	return hex.EncodeToString(sum[:])
}

// ParseUnifiedConfig decodes config bytes without touching secrets. Unknown
// fields are fatal: a typo that silently disables a section is worse than a
// refusal.
func ParseUnifiedConfig(data []byte) (*UnifiedConfig, error) {
	data, removed, err := stripRemovedKeys(data)
	if err != nil {
		return nil, err
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	cfg := UnifiedConfig{RemovedKeys: removed}
	if err := decoder.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parsing config file: %w", err)
	}

	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, fmt.Errorf("parsing config file: %w", err)
		}

		return nil, errors.New("parsing config file: multiple YAML documents are not supported")
	}

	if err := cfg.validateModelIDs(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// ParseAndResolve decodes bytes, expands ${VAR} from secrets, and validates. It
// is the gate a candidate config must pass before it may replace the live file —
// validating the bytes first is what keeps a bad write from ever landing.
func ParseAndResolve(data []byte, secrets Secrets) (*UnifiedConfig, error) {
	cfg, err := ParseUnifiedConfig(data)
	if err != nil {
		return nil, err
	}

	if err := cfg.resolveSecrets(secrets); err != nil {
		return nil, err
	}

	if _, err := cfg.BoxSecrets(secrets); err != nil {
		return nil, err
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func readConfigFile(configPath string) ([]byte, error) {
	path, err := ExpandPath(configPath)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config file: %w", err)
	}

	return data, nil
}
