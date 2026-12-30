package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (c *UnifiedConfig) validate() error {
	if err := c.validateBrowser(); err != nil {
		return err
	}

	if err := c.validateAPI(); err != nil {
		return err
	}

	if err := c.validateProviders(); err != nil {
		return err
	}

	if err := c.validateSearch(); err != nil {
		return err
	}

	if err := c.validateBox(); err != nil {
		return err
	}

	return c.validateModels()
}

func (c *UnifiedConfig) validateBrowser() error {
	b := c.Browser
	if b == nil {
		return nil
	}

	if b.MCPName == "" || b.MCPName != strings.TrimSpace(b.MCPName) {
		return errors.New("browser.mcp_name must be non-empty and have no leading or trailing whitespace")
	}

	if b.Effort != "" && b.Model == "" {
		return errors.New("browser.effort requires browser.model")
	}

	if b.Model != "" && !slices.ContainsFunc(c.Models, func(m ModelEntry) bool { return m.ID == b.Model }) {
		return fmt.Errorf("browser.model %q is not an id in models", b.Model)
	}

	return nil
}

func (c *UnifiedConfig) validateProviders() error {
	// Models without providers is valid (no LLM configured).
	// Models WITH providers requires providers map to exist.
	if len(c.Models) > 0 && len(c.Providers) == 0 {
		return errors.New("models are configured but no providers defined")
	}

	for name, p := range c.Providers {
		if err := validateProvider(name, p); err != nil {
			return err
		}
	}

	return nil
}

func validateProvider(name string, p ProviderEntry) error {
	if p.Driver == "" {
		return fmt.Errorf("provider %q has no driver specified", name)
	}

	if !validDrivers[p.Driver] {
		return fmt.Errorf(
			"provider %q has unknown driver %q, must be one of: anthropic, openai, openrouter, google-sa",
			name,
			p.Driver,
		)
	}

	switch p.Driver {
	case driverAnthropic, driverOpenAI:
		if p.APIKey == "" {
			return fmt.Errorf("provider %q (driver: %s) requires \"api_key\" to be set", name, p.Driver)
		}
	case driverOpenRouter:
		if p.APIKey == "" {
			return fmt.Errorf("provider %q (driver: openrouter) requires \"api_key\" to be set", name)
		}

		if p.BaseURL == "" {
			return fmt.Errorf("provider %q (driver: openrouter) requires \"base_url\" to be set", name)
		}
	case driverGoogleSA:
		if p.SAFile == "" {
			return fmt.Errorf("provider %q (driver: google-sa) requires \"sa_file\" to be set", name)
		}

		if p.BaseURL == "" {
			return fmt.Errorf("provider %q (driver: google-sa) requires \"base_url\" to be set", name)
		}
	}

	return nil
}

// validateSearch checks the tools.search section. An explicitly disabled section
// is inert: requirements are skipped and an undefined ${VAR} still fails load
// in ResolveSecrets like every other secrets reference.
func (c *UnifiedConfig) validateSearch() error {
	s := &c.Tools.Search

	if s.Enabled != nil && !*s.Enabled {
		return nil
	}

	if s.Provider == "" {
		if s.Enabled == nil {
			return nil
		}

		return errors.New("tools.search requires \"provider\" when \"enabled\" is true")
	}

	switch s.Provider {
	case searchProviderTavily:
		if s.APIKey == "" {
			return fmt.Errorf("tools.search (provider: %s) requires \"api_key\" to be set", s.Provider)
		}
	case searchProviderSearxng:
		if s.BaseURL == "" {
			return fmt.Errorf("tools.search (provider: %s) requires \"base_url\" to be set", s.Provider)
		}
	default:
		return fmt.Errorf(
			"tools.search has unknown provider %q, must be one of: %s, %s",
			s.Provider,
			searchProviderTavily,
			searchProviderSearxng,
		)
	}

	s.MaxResults = clampSearchMaxResults(s.MaxResults)

	return nil
}

func clampSearchMaxResults(n int) int {
	if n == 0 {
		return defaultSearchMaxResults
	}

	return min(max(n, minSearchMaxResults), maxSearchMaxResults)
}

func (c *UnifiedConfig) validateModels() error {
	if err := c.validateModelIDs(); err != nil {
		return err
	}

	for _, m := range c.Models {
		if err := c.validateModel(m); err != nil {
			return err
		}
	}

	return nil
}

func (c *UnifiedConfig) validateModelIDs() error {
	seen := make(map[string]int, len(c.Models))
	for i, m := range c.Models {
		if previous, exists := seen[m.ID]; exists {
			return fmt.Errorf("duplicate model id %q at indexes %d and %d", m.ID, previous, i)
		}

		seen[m.ID] = i
	}

	return nil
}

func (c *UnifiedConfig) validateModel(m ModelEntry) error {
	if m.Provider == "" {
		return fmt.Errorf("model %q missing required field \"provider\"", m.ID)
	}

	if _, ok := c.Providers[m.Provider]; !ok {
		return fmt.Errorf("model %q references unknown provider %q", m.ID, m.Provider)
	}

	for _, tag := range m.Tags {
		if !ValidModelTag(tag) {
			return fmt.Errorf("model %q has invalid tag %q: tags must match %s", m.ID, tag, modelTagPattern.String())
		}
	}

	return validateOpenRouterConfig(m.ID, m.OpenRouterConfig)
}
