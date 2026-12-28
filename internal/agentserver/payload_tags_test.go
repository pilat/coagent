package agentserver

import (
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
)

func requirePayloadJSONTags(t *testing.T, shape reflect.Type) {
	t.Helper()
	if shape == reflect.TypeFor[time.Time]() {
		return
	}
	if shape.Kind() == reflect.Pointer || shape.Kind() == reflect.Slice || shape.Kind() == reflect.Array {
		requirePayloadJSONTags(t, shape.Elem())
		return
	}
	if shape.Kind() == reflect.Map {
		requirePayloadJSONTags(t, shape.Key())
		requirePayloadJSONTags(t, shape.Elem())
		return
	}
	if shape.Kind() != reflect.Struct {
		return
	}
	for field := range shape.Fields() {
		tag, present := field.Tag.Lookup("json")
		require.True(t, present, "missing JSON tag: %s.%s", shape, field.Name)
		if !field.IsExported() {
			require.Equal(t, "-", tag, "private field %s.%s must stay off the wire", shape, field.Name)
			continue
		}

		if tag == "-" {
			require.Equal(t, reflect.TypeFor[llmwire.ImageRef](), shape)
			require.Equal(t, "Data", field.Name)
			continue
		}
		requirePayloadJSONTags(t, field.Type)
	}
}
