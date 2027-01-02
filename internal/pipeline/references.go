package pipeline

import (
	"regexp"
	"slices"
	"strings"
)

const (
	inputWord  = "input"
	itemWord   = "item"
	errorsPart = "errors"
	statusPart = "status"
	logPart    = "log"
	jsonPart   = "json"
)

var placeholder = regexp.MustCompile(`\{\{([^{}]*)\}\}`)

// reference is one value that a template names: {{input.Name}} or {{Block}} with .errors, .status, .log or .json.path.
// Inside a group with a list {{item}} and {{item.json.path}} name the item.
type reference struct {
	input bool
	name  string
	part  string
	path  []string
}

func parseReference(match string) reference {
	parts := strings.Split(strings.Trim(match, "{}"), ".")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}

	if parts[0] == inputWord {
		return reference{input: true, name: strings.Join(parts[1:], ".")}
	}

	ref := reference{name: parts[0]}
	if len(parts) > 1 {
		ref.part, ref.path = parts[1], parts[2:]
	}

	return ref
}

func references(template string) []reference {
	matches := placeholder.FindAllString(template, -1)

	found := make([]reference, 0, len(matches))
	for _, match := range matches {
		found = append(found, parseReference(match))
	}

	return found
}

// known reports whether the part of a block exists.
func (r reference) known() bool {
	if r.part == jsonPart {
		return len(r.path) > 0 && !slices.Contains(r.path, "")
	}

	return len(r.path) == 0 && slices.Contains([]string{"", errorsPart, statusPart, logPart}, r.part)
}
