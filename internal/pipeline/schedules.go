package pipeline

import (
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
)

// FindSchedule returns the schedule with this expression, which is unique in a pipeline.
func FindSchedule(definition controllerapi.Pipeline, cron string) (controllerapi.PipelineSchedule, bool) {
	for _, wanted := range definition.Schedules {
		if wanted.Cron == cron {
			return wanted, true
		}
	}

	return controllerapi.PipelineSchedule{}, false
}

func (v *validator) checkSchedules(check func(expression, zone string) error) {
	if count := len(v.definition.Schedules); count > maxSchedules {
		v.report("", "A pipeline has at most %d schedules; this one has %d.", maxSchedules, count)
		return
	}

	seen := make(map[string]bool)

	for _, wanted := range v.definition.Schedules {
		if err := check(wanted.Cron, wanted.TimeZone); err != nil {
			v.report("", "The schedule %q cannot start a run: %s.", wanted.Cron, err)
		}

		expression := strings.Join(strings.Fields(wanted.Cron), " ")
		if seen[expression] {
			v.report("", "There is more than one schedule %q.", wanted.Cron)
		}

		seen[expression] = true

		for _, problem := range checkInputValues(v.definition, wanted.Inputs) {
			v.report("", "The schedule %q cannot start a run: %s.", wanted.Cron, problem)
		}
	}
}
