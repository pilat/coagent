package sessionwire

import (
	"strings"
	"testing"
)

func TestFormatChildResult(t *testing.T) {
	tests := []struct {
		name string
		res  SubagentResult
		want []string
	}{
		{
			name: "completed with text",
			res:  SubagentResult{ChildID: 7, Outcome: "completed", Iteration: 3, Output: "done: 42"},
			want: []string{"#7", "completed", "3 iterations", "done: 42"},
		},
		{
			name: "incomplete carries the context note",
			res: SubagentResult{
				ChildID:   7,
				Outcome:   "incomplete",
				Iteration: 12,
				Output:    "ended without a final answer after 12 iterations",
			},
			want: []string{"incomplete", "without a final answer"},
		},
		{
			name: "legacy empty outcome falls back to a neutral label",
			res:  SubagentResult{ChildID: 7, Outcome: "", Iteration: 2, Output: "some text"},
			want: []string{"finished", "some text"},
		},
		{
			name: "empty output falls back to a placeholder, never blank",
			res:  SubagentResult{ChildID: 7, Outcome: "error", Iteration: 0, Output: ""},
			want: []string{"error", "(no output)"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatSubagentResult(tc.res)
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Errorf("formatChildResult = %q, missing %q", got, w)
				}
			}
		})
	}
}
