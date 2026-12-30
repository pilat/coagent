package configapply

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const maskedText = "[REDACTED]"

var (
	decoderExcerpt = regexp.MustCompile("(?s)^(.*? )`.*`( into)")
	quotedRefusal  = regexp.MustCompile("(?s)'(?:\\\\.|[^'\\\\])*'|\"(?:\\\\.|[^\"\\\\])*\"|`[^`]*`")
)

func maskQuotedRefusal(text string) string {
	return quotedRefusal.ReplaceAllStringFunc(text, func(quoted string) string {
		return quoted[:1] + maskedText + quoted[len(quoted)-1:]
	})
}

func (a *Service) maskRefusal(text string, values map[string]string, usedPlaceholder bool) string {
	if usedPlaceholder {
		// Keep separate diagnostics while allowing backticks inside each excerpt.
		parts := strings.Split(text, "cannot unmarshal ")
		for i := 1; i < len(parts); i++ {
			parts[i] = decoderExcerpt.ReplaceAllString(parts[i], "${1}`[REDACTED]`${2}")
		}

		text = strings.Join(parts, "cannot unmarshal ")
	}

	secrets := slices.Clone(a.registered)

	for _, source := range values {
		secrets = append(secrets, source)

		for _, quote := range []string{`"`, `'`} {
			secrets = append(secrets, decodedSource(source, quote))
		}
	}

	var forms []string

	for _, secret := range secrets {
		if secret == "" {
			continue
		}

		forms = append(forms, secret, quotedContent(secret))
	}

	slices.SortFunc(forms, func(left, right string) int { return len(right) - len(left) })

	for _, form := range forms {
		text = strings.ReplaceAll(text, form, maskedText)
	}

	return text
}

func quotedContent(value string) string {
	quoted := strconv.Quote(value)
	return quoted[1 : len(quoted)-1]
}
