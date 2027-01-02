package pipeline

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestGroupOutput_ShortenAnswersBeforeItems(t *testing.T) {
	t.Parallel()
	var items []json.RawMessage
	var ends []ItemEnd
	for number := 1; number <= 40; number++ {
		items = append(
			items,
			json.RawMessage(fmt.Sprintf(`{"id":%d,"description":"%s"}`, number, strings.Repeat("x", 220))),
		)
		ends = append(ends, ItemEnd{
			Number: number, State: controllerapi.RunSucceeded, Block: "Check",
			Output: Output{Text: strings.Repeat("x", 700), Errors: strings.Repeat("y", 700)},
		})
	}

	results := readGroupResults(t, items, ends, 24*1024)
	for i, result := range results {
		require.JSONEq(t, string(items[i]), string(result.Item))
		assert.True(t, result.Cut)
		assert.Less(t, len(result.Output), 700)
		assert.Less(t, len(result.Errors), 700)
	}
}

func TestGroupOutput_MarksOnlyMissingContent(t *testing.T) {
	t.Parallel()
	quoted, err := json.Marshal(strings.Repeat(`"`, 6))
	require.NoError(t, err)
	results := readGroupResults(t, []json.RawMessage{quoted, json.RawMessage(`"long answer"`)},
		[]ItemEnd{
			{Number: 1, State: controllerapi.RunSucceeded, Block: "Check"},
			{
				Number: 2, State: controllerapi.RunSucceeded, Block: "Check",
				Output: Output{Text: strings.Repeat("x", 700), Errors: strings.Repeat("y", 700)},
			},
		}, 200)
	assert.JSONEq(t, string(quoted), string(results[0].Item))
	assert.False(t, results[0].Cut)
	assert.True(t, results[1].Cut)
}

func readGroupResults(t *testing.T, items []json.RawMessage, ends []ItemEnd, bound int) []itemResult {
	t.Helper()
	group := controllerapi.Block{Group: &controllerapi.GroupSettings{ForEach: &controllerapi.ForEach{}}}
	output, err := GroupOutput(group, items, ends, bound)
	require.NoError(t, err)
	require.LessOrEqual(t, len(output.Text), bound)
	var results []itemResult
	require.NoError(t, json.Unmarshal([]byte(output.Text), &results))
	require.Len(t, results, len(ends))
	return results
}
