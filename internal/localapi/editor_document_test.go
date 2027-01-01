package localapi

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/schedule"
)

type editorDocumentCase struct {
	Name  string          `json:"name"`
	After json.RawMessage `json:"after"`
}

func TestPipelineEditor_ConnectedDocumentsMeetServerRules(t *testing.T) {
	t.Parallel()
	var cases []editorDocumentCase
	for _, name := range []string{"pipelineEditor.json", "pipelineRemoval.json", "pipelineExample.json"} {
		encoded, err := os.ReadFile("../../web/src/test/" + name)
		require.NoError(t, err)
		var group []editorDocumentCase
		require.NoError(t, json.Unmarshal(encoded, &group))
		cases = append(cases, group...)
	}
	require.NotEmpty(t, cases)
	for _, test := range cases {
		t.Run(test.Name, func(t *testing.T) {
			t.Parallel()
			var document coagentv1.Pipeline
			require.NoError(t, protojson.Unmarshal(test.After, &document))
			for _, connection := range document.GetConnections() {
				require.NotEqual(t, coagentv1.ConnectionOutcome_CONNECTION_OUTCOME_UNSPECIFIED, connection.GetOn())
			}
			require.Empty(t, pipeline.Validate(
				sentPipeline(&document),
				func(string, string) error { return nil },
				config.CheckBoxImage,
				schedule.Check,
			))
		})
	}
}
