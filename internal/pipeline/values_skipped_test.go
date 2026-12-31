package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestValues_ASkippedBlockHasNoValue(t *testing.T) {
	values := Values{Blocks: map[string]Output{
		"Skip": {State: controllerapi.BlockSkipped, Text: `{"field":"hidden"}`, Reason: "hidden"},
	}}
	for _, template := range []string{"{{Skip}}", "{{Skip.status}}", "{{Skip.errors}}", "{{Skip.json.field}}"} {
		t.Run(template, func(t *testing.T) { assert.Empty(t, values.plain(template)) })
	}
	assert.Equal(t, "status=[]", values.Message("status=[{{Skip.status}}]"))
}
