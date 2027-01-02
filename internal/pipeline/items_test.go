package pipeline

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestItems_ReadsLinesAndJSON(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		list   string
		format controllerapi.ListFormat
		want   []string
	}{
		{name: "lines", list: " First \n\t \r\n second\r\n", want: []string{"First", "second"}},
		{
			name: "json", list: `["one", { "id": 2 }, null]`, format: controllerapi.ListJSON,
			want: []string{"one", `{"id":2}`, "null"},
		},
		{name: "null", list: "null", format: controllerapi.ListJSON},
		{name: "code fence", list: "```json\n[1]\n```", format: controllerapi.ListJSON},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := Values{Inputs: map[string]string{"todo": tc.list}}
			each := controllerapi.ForEach{List: "{{input.todo}}", Format: tc.format}
			items, err := values.Items(each)
			if tc.want == nil {
				require.EqualError(t, err, "the list {{input.todo}} cannot be read: it is no JSON array")
				return
			}

			require.NoError(t, err)
			require.Len(t, items, len(tc.want))
			for i, item := range items {
				assert.Equal(t, tc.want[i], ItemText(item))
			}
		})
	}
}

func TestGroupOutput_FitsByShorteningTexts(t *testing.T) {
	t.Parallel()

	const bound = 24 * 1024
	group := controllerapi.Block{Group: &controllerapi.GroupSettings{ForEach: &controllerapi.ForEach{}}}
	long := strings.Repeat("é<\n", bound)
	item, err := json.Marshal("start " + long)
	require.NoError(t, err)

	var items []json.RawMessage
	var ends []ItemEnd
	for number := 1; number <= 100; number++ {
		items = append(items, item)
		ends = append(ends, ItemEnd{
			Number: number, State: controllerapi.RunSucceeded, Block: "Check",
			Output: Output{Text: long + " stdout", Errors: long + " stderr"},
		})
	}

	output, err := GroupOutput(group, items, ends, bound)
	require.NoError(t, err)
	require.LessOrEqual(t, len(output.Text), bound)
	var results []itemResult
	require.NoError(t, json.Unmarshal([]byte(output.Text), &results))
	require.Len(t, results, 100)
	for _, result := range results {
		assert.True(t, result.Cut)
		assert.True(t, strings.HasPrefix(ItemText(result.Item), "start "))
		assert.True(t, strings.HasSuffix(result.Output, " stdout"))
		assert.True(t, strings.HasSuffix(result.Errors, " stderr"))
	}
}
