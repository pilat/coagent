package pipeline

import "strings"

const (
	inputVariable  = "COAGENT_INPUT_"
	blockVariable  = "COAGENT_BLOCK_"
	errorsVariable = "_ERRORS"
	statusVariable = "_STATUS"
)

// variableName is where a script will find a value. Names are kept apart from the start, so that a pipeline that is
// valid today can take script blocks later.
func variableName(prefix, name string) string {
	return prefix + strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}

		return '_'
	}, strings.ToUpper(name))
}
