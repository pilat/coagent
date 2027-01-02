package pipeline

import "strings"

const (
	inputVariable  = "COAGENT_INPUT_"
	blockVariable  = "COAGENT_BLOCK_"
	errorsVariable = "_ERRORS"
	statusVariable = "_STATUS"
	itemVariable   = "COAGENT_ITEM"
)

// variableName is where a script finds a value; validation keeps the names apart.
func variableName(prefix, name string) string {
	return prefix + strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}

		return '_'
	}, strings.ToUpper(name))
}
