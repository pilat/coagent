package configapply

import "regexp"

// Userinfo ends before a host, path, query, fragment or surrounding YAML quote.
var urlPassword = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^/?#\s:"]*:([^/?#\s"]+)@`)

func urlPasswords(document string) []string {
	matches := urlPassword.FindAllStringSubmatch(document, -1)
	values := make([]string, 0, len(matches))

	for _, match := range matches {
		values = append(values, match[1])
	}

	return values
}
