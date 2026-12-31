package pipeline

import (
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
)

// Environment is how a script receives the run's data: only as variables, never as part of its text.
// Every variable that can ever have a value is there from the first round on, empty until then.
func (v Values) Environment(definition controllerapi.Pipeline, block string) map[string]string {
	variables := make(map[string]string)

	for _, input := range definition.Inputs {
		variables[variableName(inputVariable, input.Name)] = withoutNUL(v.Inputs[input.Name])
	}

	for name := range earlier(definition, block) {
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
