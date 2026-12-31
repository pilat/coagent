package pipeline

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
)

const (
	maxInputBytes  = 32 * 1024
	maxInputsBytes = 128 * 1024
)

// RequireInputs refuses values that a run of the pipeline cannot start with.
func RequireInputs(definition controllerapi.Pipeline, given map[string]string) error {
	return errors.Join(checkInputValues(definition, given)...)
}

// checkInputValues says why a run cannot start with these values.
func checkInputValues(definition controllerapi.Pipeline, given map[string]string) []error {
	var problems []error

	known := make(map[string]bool, len(definition.Inputs))
	total := 0

	for _, input := range definition.Inputs {
		known[input.Name] = true
		value := given[input.Name]
		total += len(value)

		if input.Required && strings.TrimSpace(value) == "" {
			problems = append(problems, fmt.Errorf("the input %q is required", input.Name))
		}

		if len(value) > maxInputBytes {
			problems = append(problems, fmt.Errorf(
				"the input %q takes %d bytes; at most %d fit", input.Name, len(value), maxInputBytes))
		}
	}

	if total > maxInputsBytes {
		problems = append(problems, fmt.Errorf("the inputs take %d bytes; at most %d fit", total, maxInputsBytes))
	}

	for _, name := range slices.Sorted(maps.Keys(given)) {
		if !known[name] {
			problems = append(problems, fmt.Errorf("the pipeline has no input %q", name))
		}
	}

	return problems
}
