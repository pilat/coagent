package config

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoxSecrets(t *testing.T) {
	t.Parallel()
	value := strings.Repeat("sample", 3)
	t.Run("sorted and resolved", func(t *testing.T) {
		cfg := &UnifiedConfig{Box: BoxConfig{Secrets: map[string][]string{
			"Z_VALUE": {"api.example.test", "example.com"},
			"_a1":     {"git.example.test"},
		}}}
		secrets := Secrets{"Z_VALUE": value, "_a1": strings.Repeat("other", 3)}
		got, err := cfg.BoxSecrets(secrets)
		require.NoError(t, err)
		assert.Equal(t, []BoxSecret{
			{Name: "Z_VALUE", Value: value, Hosts: []string{"api.example.test", "example.com"}},
			{Name: "_a1", Value: secrets["_a1"], Hosts: []string{"git.example.test"}},
		}, got)
	})
	for _, test := range []struct {
		name  string
		entry string
		value string
		hosts []string
		want  string
	}{
		{name: "undefined", entry: "MISSING", hosts: []string{"example.test"}, want: "not defined"},
		{name: "empty name", value: value, hosts: []string{"example.test"}, want: "environment variable name"},
		{name: "digit first", entry: "1VALUE", value: value, hosts: []string{"example.test"}, want: "environment variable name"},
		{name: "punctuation", entry: "BOX-VALUE", value: value, hosts: []string{"example.test"}, want: "environment variable name"},
		{name: "short value", entry: "BOX_VALUE", value: strings.Repeat("x", 3), hosts: []string{"example.test"}, want: "value cannot be used in boxes"},
		{name: "no hosts", entry: "BOX_VALUE", value: value, want: "at least one host"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := &UnifiedConfig{Box: BoxConfig{Secrets: map[string][]string{test.entry: test.hosts}}}
			got, err := cfg.BoxSecrets(Secrets{test.entry: test.value})
			require.ErrorContains(t, err, test.want)
			assert.Contains(t, err.Error(), "box.secrets."+test.entry+":")
			assert.Nil(t, got)
			if test.value != "" {
				assert.NotContains(t, err.Error(), test.value)
			}
		})
	}
	t.Run("control characters", func(t *testing.T) {
		for _, control := range []rune{'\x00', '\n', '\r', '\t', '\x1f', '\x7f', '\u0085', '\u009f'} {
			secret := value + string(control)
			cfg := &UnifiedConfig{Box: BoxConfig{Secrets: map[string][]string{"BOX_VALUE": {"example.test"}}}}
			_, err := cfg.BoxSecrets(Secrets{"BOX_VALUE": secret})
			require.ErrorContains(t, err, "value cannot be used in boxes")
			assert.Contains(t, err.Error(), "box.secrets.BOX_VALUE:")
			assert.NotContains(t, err.Error(), secret)
		}
	})
	t.Run("host syntax", func(t *testing.T) {
		for _, host := range []string{
			"", "EXAMPLE.test", "https://example.test", "example.test:443", "example.test/path",
			"*.example.test", "example.test.", "localhost", "127.0.0.1", "::1", "[::1]",
			"-api.example.test", "api-.example.test", "api_test.example.test", "api..example.test",
			strings.Repeat("a", 64) + ".example.test", strings.Repeat("short.", 41) + "example.test",
		} {
			cfg := &UnifiedConfig{Box: BoxConfig{Secrets: map[string][]string{"BOX_VALUE": {host}}}}
			_, err := cfg.BoxSecrets(Secrets{"BOX_VALUE": value})
			require.ErrorContains(t, err, "DNS name", host)
			assert.Contains(t, err.Error(), "box.secrets.BOX_VALUE:")
			assert.Contains(t, err.Error(), fmt.Sprintf("%q", host))
			assert.NotContains(t, err.Error(), value)
		}
	})
	t.Run("reserved server credentials", func(t *testing.T) {
		reference := fmt.Sprintf("${%s}", "SERVER_VALUE")
		for _, sink := range []string{"provider", "manager", "search"} {
			cfg := &UnifiedConfig{Box: BoxConfig{Secrets: map[string][]string{"BOX_VALUE": {"example.test"}}}}
			switch sink {
			case "provider":
				cfg.Providers = map[string]ProviderEntry{"example": {APIKey: reference}}
			case "manager":
				cfg.Managers = []ManagerEntry{{BotToken: reference}}
			case "search":
				cfg.Tools.Search.APIKey = reference
			}
			secrets := Secrets{"BOX_VALUE": value, "SERVER_VALUE": value}
			require.NoError(t, cfg.ResolveSecrets(secrets))
			_, err := cfg.BoxSecrets(secrets)
			require.ErrorContains(t, err, "value cannot be used in boxes", sink)
			assert.Contains(t, err.Error(), "box.secrets.BOX_VALUE:")
			assert.NotContains(t, err.Error(), value)
		}
	})
	t.Run("registered values in metadata", func(t *testing.T) {
		for _, test := range []struct {
			name  string
			entry string
			host  string
			value string
			other string
			want  string
		}{
			{name: "invalid name contains own value", entry: "bad-" + value, host: "example.test", value: value, want: "environment variable name"},
			{name: "invalid host contains own value", entry: "BOX_VALUE", host: "https://" + value + ".example.test", value: value, want: "DNS name"},
			{name: "invalid host contains another value", entry: "BOX_VALUE", host: "https://" + strings.Repeat("other", 2) + ".example.test", value: value, other: strings.Repeat("other", 2), want: "DNS name"},
			{name: "quoted host contains another value", entry: "BOX_VALUE", host: "\n" + strings.Repeat("other", 2) + ".example.test", value: value, other: `\n` + strings.Repeat("other", 2), want: "DNS name"},
			{name: "valid name containing value is absent from host error", entry: strings.Repeat("SAMPLE", 2), host: "https://example.test", value: strings.Repeat("SAMPLE", 2), want: "DNS name"},
		} {
			t.Run(test.name, func(t *testing.T) {
				cfg := &UnifiedConfig{Box: BoxConfig{Secrets: map[string][]string{test.entry: {test.host}}}}
				got, err := cfg.BoxSecrets(Secrets{test.entry: test.value, "OTHER_VALUE": test.other})
				require.ErrorContains(t, err, test.want)
				assert.Nil(t, got)
				assert.NotContains(t, err.Error(), test.value)
				if test.entry == "BOX_VALUE" {
					assert.Contains(t, err.Error(), "box.secrets.BOX_VALUE:")
				}
				if test.other != "" {
					assert.NotContains(t, err.Error(), test.other)
				}
			})
		}
	})
	t.Run("diagnostics follow name order", func(t *testing.T) {
		for _, metadata := range []map[string][]string{
			{"A_MISSING": {"example.test"}, "bad-" + value: {"example.test"}},
			{"A_MISSING": {"example.test"}, "Z_VALUE": {"https://" + value + ".example.test"}},
		} {
			cfg := &UnifiedConfig{Box: BoxConfig{Secrets: metadata}}
			_, err := cfg.BoxSecrets(Secrets{"OTHER_VALUE": value})
			require.ErrorContains(t, err, "not defined")
			assert.NotContains(t, err.Error(), value)
			assert.Contains(t, err.Error(), "box.secrets.A_MISSING:")
		}
	})
	t.Run("reserved environment names", func(t *testing.T) {
		for _, name := range []string{
			"PATH", "HOME", "LANG", "TZ", "GIT_CONFIG", "GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_EXAMPLE",
			"COAGENT_TREE", "SSL_CERT_FILE", "CURL_CA_BUNDLE", "REQUESTS_CA_BUNDLE", "NODE_EXTRA_CA_CERTS", "NODE_USE_ENV_PROXY", "GIT_SSL_CAINFO",
			"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy", "FTP_PROXY", "ftp_proxy", "NO_PROXY", "no_proxy",
		} {
			cfg := &UnifiedConfig{Box: BoxConfig{Secrets: map[string][]string{name: {"example.test"}}}}
			_, err := cfg.BoxSecrets(Secrets{name: value})
			require.ErrorContains(t, err, "reserved")
			assert.Contains(t, err.Error(), "box.secrets."+name+":")
			assert.NotContains(t, err.Error(), value)
		}
		for _, name := range []string{"BOX_VALUE", "OTHER_VALUE", "CUSTOM_VALUE"} {
			cfg := &UnifiedConfig{Box: BoxConfig{Secrets: map[string][]string{name: {"example.test"}}}}
			_, err := cfg.BoxSecrets(Secrets{name: value})
			require.NoError(t, err)
		}
	})
	t.Run("document validation", func(t *testing.T) {
		secrets := Secrets{"BOX_VALUE": value}
		data := []byte("box:\n  secrets:\n    BOX_VALUE: [git.example.test]\n")
		cfg, err := ParseAndResolve(data, secrets)
		require.NoError(t, err)
		assert.Equal(t, []string{"git.example.test"}, cfg.Box.Secrets["BOX_VALUE"])
		for _, hosts := range []string{"[]", "[https://example.test]", "[example.test:443]"} {
			_, err := ParseAndResolve([]byte(fmt.Sprintf("box: {secrets: {BOX_VALUE: %s}}", hosts)), secrets)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "box.secrets.BOX_VALUE:")
			assert.NotContains(t, err.Error(), value)
		}
		_, err = ParseAndResolve(data, nil)
		require.ErrorContains(t, err, "not defined")
		assert.Contains(t, err.Error(), "box.secrets.BOX_VALUE:")
	})
}

func TestBoxSecrets_AcceptsRegisteredMetadata(t *testing.T) {
	t.Parallel()
	value := strings.Repeat("sample", 3)
	for _, test := range []struct {
		name  string
		entry string
		host  string
		value string
		other string
	}{
		{name: "name equals own value", entry: strings.Repeat("SAMPLE", 2), host: "example.test", value: strings.Repeat("SAMPLE", 2)},
		{name: "name contains another value", entry: "BOX_" + strings.Repeat("OTHER", 2), host: "example.test", value: value, other: strings.Repeat("OTHER", 2)},
		{name: "host equals another value", entry: "BOX_VALUE", host: "git.example.test", value: value, other: "git.example.test"},
		{name: "host contains own value", entry: "BOX_VALUE", host: strings.Repeat("sample", 2) + ".example.test", value: strings.Repeat("sample", 2)},
		{name: "host contains another value", entry: "BOX_VALUE", host: strings.Repeat("other", 2) + ".example.test", value: value, other: strings.Repeat("other", 2)},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := &UnifiedConfig{Box: BoxConfig{Secrets: map[string][]string{test.entry: {test.host}}}}
			got, err := cfg.BoxSecrets(Secrets{test.entry: test.value, "OTHER_VALUE": test.other})
			require.NoError(t, err)
			assert.Equal(t, []BoxSecret{{Name: test.entry, Value: test.value, Hosts: []string{test.host}}}, got)
		})
	}
}

func TestBoxSecrets_RegisteredNamesStayOutOfErrors(t *testing.T) {
	t.Parallel()
	registered := strings.Repeat("SAMPLE", 2)
	name := "BOX_" + registered
	for _, test := range []struct {
		name  string
		value string
		hosts []string
		want  string
	}{
		{name: "undefined", hosts: []string{"example.test"}, want: "not defined"},
		{name: "short", value: strings.Repeat("x", 3), hosts: []string{"example.test"}, want: "value cannot be used in boxes"},
		{name: "control", value: registered + "\n", hosts: []string{"example.test"}, want: "value cannot be used in boxes"},
		{name: "no hosts", value: registered, want: "at least one host"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := &UnifiedConfig{Box: BoxConfig{Secrets: map[string][]string{name: test.hosts}}}
			_, err := cfg.BoxSecrets(Secrets{name: test.value, "OTHER_VALUE": registered})
			require.ErrorContains(t, err, test.want)
			assert.NotContains(t, err.Error(), registered)
			if test.value != "" {
				assert.NotContains(t, err.Error(), test.value)
			}
		})
	}
}
