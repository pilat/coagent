package pipeline

import (
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
)

// Environment gives a script run values only as variables, never as part of its text.
// Pass the whole pipeline so a block inside a group can read what came before the group.
func (v Values) Environment(definition controllerapi.Pipeline, block string) map[string]string {
	variables := make(map[string]string)

	for _, input := range definition.Inputs {
		variables[variableName(inputVariable, input.Name)] = withoutNUL(v.Inputs[input.Name])
	}

	if v.Item != nil {
		variables[itemVariable] = withoutNUL(v.Item.Text)
	}

	for name := range before(definition, block) {
		output := v.Blocks[name]
		variable := variableName(blockVariable, name)
		variables[variable] = withoutNUL(output.Text)
		variables[variable+errorsVariable] = withoutNUL(output.errorText())
		variables[variable+statusVariable] = output.status()
	}

	return variables
}

// withoutNUL keeps a program startable: no environment variable can hold a NUL byte.
func withoutNUL(text string) string { return strings.ReplaceAll(text, "\x00", "") }
