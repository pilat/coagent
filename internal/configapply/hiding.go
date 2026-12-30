package configapply

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/pilat/coagent/internal/config"
)

const (
	// A key match stops before another YAML line.
	linePrefix = `(?:\bapi_key\b|\bbot_token\b|"api_key"|"bot_token"|'api_key'|'bot_token')[ \t]*:[ \t]*`
	// Backslash escapes keep a quote inside a double-quoted value.
	doubleQuotedValue = `"((?:\\[^\r\n]|[^"\\\r\n])*)"`
	// YAML escapes a single quote by doubling it.
	singleQuotedValue = `'((?:''|[^'\r\n])*)'`
	// Tags, anchors and block indicators need the decoded credential check.
	plainValue = `((?:\$\{[^}\r\n]*\}|[^ \t\r\n"'#,}|>&*!])(?:\$\{[^}\r\n]*\}|[^ \t\r\n"',}])*)`
)

var (
	placeholderPattern = regexp.MustCompile(`<secret:[0-9a-f]{12}>`)
	credentialLine     = regexp.MustCompile(
		linePrefix + `(?:` + doubleQuotedValue + `|` + singleQuotedValue + `|` + plainValue + `)`,
	)
)

func (a *Service) hide(document string) (string, map[string]string) {
	return a.hideWith(document, a.registered)
}

func (a *Service) hideWith(document string, registered []string) (string, map[string]string) {
	values := make(map[string]string)
	secrets := slices.Clone(registered)

	for i, value := range secrets {
		secrets[i] = strings.TrimSpace(value)
	}

	secrets = append(secrets, credentialSources(document)...)
	secrets = append(secrets, urlPasswords(document)...)
	slices.SortFunc(secrets, func(left, right string) int { return len(right) - len(left) })

	var replacements []string

	for _, value := range secrets {
		if config.IsCredentialKey(value) {
			continue
		}

		if len(value) < config.MinSecretValueLen || config.OnlyReferences(value) || !strings.Contains(document, value) {
			continue
		}

		replacements = append(replacements, value, a.placeholder(value, values))
	}

	hidden := strings.NewReplacer(replacements...).Replace(document)
	hidden = a.hideMatches(hidden, credentialLine, values)
	hidden = a.hideMatches(hidden, urlPassword, values)

	return hidden, values
}

func (a *Service) hideMatches(document string, pattern *regexp.Regexp, values map[string]string) string {
	return pattern.ReplaceAllStringFunc(document, func(match string) string {
		indices := pattern.FindStringSubmatchIndex(match)

		for i := 2; i < len(indices); i += 2 {
			if indices[i] < 0 {
				continue
			}

			start := indices[i]
			end := indices[i+1]
			value := match[start:end]

			if config.OnlyReferences(placeholderPattern.ReplaceAllString(value, "")) {
				return match
			}

			// A registered prefix must never turn into a nested placeholder.
			source, _ := restore(value, values)

			return match[:start] + a.placeholder(source, values) + match[end:]
		}

		return match
	})
}

func checkHiddenCredentials(hidden, original string) error {
	credentials, ok := config.ReadCredentials([]byte(hidden))
	if !ok {
		credentials, ok = config.ReadCredentials([]byte(original))
	}

	if !ok {
		return nil
	}

	for _, credential := range credentials {
		if !onlyHidden(credential.Value) {
			field := credential.Field
			for _, value := range []string{credential.Value, credential.Decoded} {
				if value != "" {
					field = strings.ReplaceAll(field, value, "[REDACTED]")
				}
			}

			return fmt.Errorf(
				"the credential %s in the configuration cannot be hidden as it is written; ask the operator to put it on the line of its key, in double quotes",
				field,
			)
		}
	}

	return nil
}

func (a *Service) placeholder(value string, values map[string]string) string {
	mac := hmac.New(sha256.New, a.key[:])
	_, _ = mac.Write([]byte(value))
	placeholder := "<secret:" + hex.EncodeToString(mac.Sum(nil))[:12] + ">"
	values[placeholder] = value

	return placeholder
}

func onlyHidden(value string) bool {
	value = placeholderPattern.ReplaceAllString(value, "")
	value = strings.Join(strings.Fields(value), "")

	return config.OnlyReferences(value)
}

func restore(document string, values map[string]string) (string, bool) {
	known := true
	document = placeholderPattern.ReplaceAllStringFunc(document, func(placeholder string) string {
		value, ok := values[placeholder]
		if !ok {
			known = false
			return placeholder
		}

		return value
	})

	return document, known
}

func credentialSources(document string) []string {
	var sources []string

	for _, match := range credentialLine.FindAllStringSubmatch(document, -1) {
		for i, value := range match[1:] {
			if value == "" {
				continue
			}

			sources = append(sources, value)

			if i < 2 {
				quote := []string{`"`, `'`}[i]
				sources = append(sources, decodedSource(value, quote))
			}
		}
	}

	return sources
}

func decodedSource(source, quote string) string {
	var decoded string
	if err := yaml.Unmarshal([]byte(quote+source+quote), &decoded); err != nil {
		return source
	}

	return decoded
}
