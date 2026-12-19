package configapply

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/pilat/coagent/internal/config"
)

var (
	placeholderPattern = regexp.MustCompile(`<secret:[0-9a-f]{12}>`)
	credentialLine     = regexp.MustCompile(
		`(?:\bapi_key\b|\bbot_token\b|"api_key"|"bot_token"|'api_key'|'bot_token')[ \t]*:[ \t]*(?:"((?:\\[^\r\n]|[^"\\\r\n])*)"|'((?:''|[^'\r\n])*)'|((?:\$\{[^}\r\n]*\}|[^ \t\r\n"'#,}|>&*!])(?:\$\{[^}\r\n]*\}|[^ \t\r\n"',}])*))`,
	)
)

func (a *Service) hide(document string) (string, map[string]string) {
	values := make(map[string]string)
	hidden := a.hideRegistered(document, values)
	hidden = a.hideKeyLines(hidden, values)

	return hidden, values
}

func (a *Service) hideRegistered(document string, values map[string]string) string {
	for _, value := range a.registered {
		if strings.Contains(document, value) {
			document = strings.ReplaceAll(document, value, a.placeholder(value, values))
		}
	}

	return document
}

func (a *Service) hideKeyLines(document string, values map[string]string) string {
	return credentialLine.ReplaceAllStringFunc(document, func(match string) string {
		indices := credentialLine.FindStringSubmatchIndex(match)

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
		credentials, _ = config.ReadCredentials([]byte(original))
	}

	for _, credential := range credentials {
		if !onlyHidden(credential.Value) {
			return fmt.Errorf(
				"the credential %s in the configuration cannot be hidden as it is written; ask the operator to put it on the line of its key, in double quotes",
				credential.Field,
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

func (a *Service) maskRefusal(text string, values map[string]string) string {
	secrets := slices.Clone(a.registered)

	for _, source := range values {
		secrets = append(secrets, source)

		for _, quote := range []string{`"`, `'`} {
			var decoded string

			if err := yaml.Unmarshal([]byte(quote+source+quote), &decoded); err == nil {
				secrets = append(secrets, decoded)
			}
		}
	}

	var forms []string

	for _, secret := range secrets {
		if secret == "" {
			continue
		}

		forms = append(forms, secret, quotedContent(secret))

		if len(secret) > 10 {
			short := secret[:7] + "..."
			forms = append(forms, short, quotedContent(short))
		}
	}

	slices.SortFunc(forms, func(left, right string) int { return len(right) - len(left) })

	for _, form := range forms {
		text = strings.ReplaceAll(text, form, "[REDACTED]")
	}

	return text
}

func quotedContent(value string) string {
	quoted := strconv.Quote(value)
	return quoted[1 : len(quoted)-1]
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
