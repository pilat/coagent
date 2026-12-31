package pipeline

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestValidate_Schedules(t *testing.T) {
	for _, test := range []struct {
		name      string
		schedules []controllerapi.PipelineSchedule
		problem   string
	}{
		{
			name: "valid paused schedule",
			schedules: []controllerapi.PipelineSchedule{{
				Cron:     "30 2 * * *",
				TimeZone: "Europe/Berlin",
				Inputs:   map[string]string{"task": "check"},
				Paused:   true,
			}},
		},
		{
			name: "duplicate expression",
			schedules: []controllerapi.PipelineSchedule{
				{Cron: "0 9 * * *", Inputs: map[string]string{"task": "one"}},
				{Cron: "0 9 * * *", TimeZone: "Europe/Berlin", Inputs: map[string]string{"task": "two"}},
			},
			problem: "more than one schedule",
		},
		{
			name:      "missing required input",
			schedules: []controllerapi.PipelineSchedule{{Cron: "0 9 * * *"}},
			problem:   `the input "task" is required`,
		},
		{
			name: "unknown input",
			schedules: []controllerapi.PipelineSchedule{{
				Cron: "0 9 * * *", Inputs: map[string]string{"task": "check", "extra": "text"},
			}},
			problem: `the pipeline has no input "extra"`,
		},
		{
			name: "oversize input",
			schedules: []controllerapi.PipelineSchedule{{
				Cron: "0 9 * * *", Inputs: map[string]string{"task": strings.Repeat("x", 32769)},
			}},
			problem: "at most 32768 fit",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := pipelinetest.Connected("A", ">A")
			definition.Inputs = []controllerapi.PipelineInput{{Name: "task", Required: true}}
			definition.Schedules = test.schedules
			problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)
			if test.problem == "" {
				assert.Empty(t, problems)
				return
			}
			require.NotEmpty(t, problems)
			assert.Contains(t, fmt.Sprint(problems), test.problem)
			for _, problem := range problems {
				assert.Empty(t, problem.Block)
				assert.Empty(t, problem.ConnectionTo)
			}
		})
	}
}

func TestValidate_ScheduleChecksAreInjectedAndProblemsAccumulate(t *testing.T) {
	t.Parallel()
	definition := pipelinetest.Connected("A", ">A")
	definition.Inputs = []controllerapi.PipelineInput{{Name: "task", Required: true}}
	definition.Schedules = []controllerapi.PipelineSchedule{{Cron: "bad", TimeZone: "bad-zone", Paused: true}}
	var expressions, zones []string
	problems := Validate(definition, anyModel, config.CheckBoxImage, func(expression, zone string) error {
		expressions = append(expressions, expression)
		zones = append(zones, zone)
		return errors.New("the expression or zone is invalid")
	})
	assert.Equal(t, []string{"bad"}, expressions)
	assert.Equal(t, []string{"bad-zone"}, zones)
	require.Len(t, problems, 2)
	assert.Contains(t, problems[0].Text, "the expression or zone is invalid")
	assert.Contains(t, problems[1].Text, `the input "task" is required`)
}

func TestValidate_SchedulesHaveOnlyTheDocumentLimit(t *testing.T) {
	t.Parallel()
	definition := pipelinetest.Connected("A", ">A")
	for minute := range 60 {
		definition.Schedules = append(definition.Schedules, controllerapi.PipelineSchedule{
			Cron: fmt.Sprintf("%d * * * *", minute),
		})
	}
	assert.Empty(t, Validate(definition, anyModel, config.CheckBoxImage, anyModel))
}

func TestValidate_ScheduleInputsUseTheRunBounds(t *testing.T) {
	t.Parallel()
	definition := pipelinetest.Connected("A", ">A")
	inputs := make(map[string]string)
	for _, name := range []string{"First", "Second", "Third", "Fourth", "Fifth"} {
		definition.Inputs = append(definition.Inputs, controllerapi.PipelineInput{Name: name})
		inputs[name] = strings.Repeat("x", 32*1024)
	}
	definition.Schedules = []controllerapi.PipelineSchedule{{Cron: "* * * * *", Inputs: inputs}}
	problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)
	assert.Contains(t, fmt.Sprint(problems), "the inputs take 163840 bytes; at most 131072 fit")
}
