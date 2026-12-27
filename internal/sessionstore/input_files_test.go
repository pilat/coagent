package sessionstore

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestEnqueue_InputFiles(t *testing.T) {
	for _, tc := range []struct {
		text  string
		files bool
		title string
	}{
		{text: "quarterly numbers\nplease review", files: true, title: "quarterly numbers"},
		{files: true, title: "report.pdf"},
		{text: "/skill review", files: true},
		{text: "ordinary input", title: "ordinary input"},
	} {
		t.Run(tc.text, func(t *testing.T) {
			t.Parallel()

			store, db, project := newTestStore(t)
			id := sessionstoretest.BareRoot(t, db, project, "model", "", map[string]any{})
			in := Input{SessionID: id, Source: sessionwire.InputSourceUser, Content: tc.text}
			wantStored := tc.text

			if tc.files {
				in.Files = []sessionwire.File{{Path: "/project/input-files/42/123/report.pdf", Size: 13}}
				in.FileNote = "The user attached a file:\n- name: report.pdf\n- size: 13B\n- path: " + in.Files[0].Path
				wantStored = in.FileNote

				if tc.text != "" {
					wantStored = tc.text + "\n\n" + in.FileNote
				}
			}

			result, err := store.Enqueue(t.Context(), in)

			require.NoError(t, err)
			assert.Equal(t, wantStored, result.Input.RawContent)

			var raw, attributes string

			require.NoError(t, db.QueryRowContext(
				t.Context(),
				"SELECT raw_content,attributes FROM session_inbox WHERE id = ?",
				result.Input.ID,
			).Scan(&raw, &attributes))
			assert.Equal(t, wantStored, raw)

			var attrs map[string]json.RawMessage

			require.NoError(t, json.Unmarshal([]byte(attributes), &attrs))

			if tc.files {
				var text string
				var files []sessionwire.File

				require.NoError(t, json.Unmarshal(attrs[InputAttributeText], &text))
				require.NoError(t, json.Unmarshal(attrs[InputAttributeFiles], &files))
				assert.Equal(t, tc.text, text)
				assert.Equal(t, in.Files, files)
			} else {
				assert.NotContains(t, attrs, InputAttributeText)
				assert.NotContains(t, attrs, InputAttributeFiles)
			}

			record, err := store.GetSession(t.Context(), id)

			require.NoError(t, err)

			if tc.title == "" {
				assert.NotContains(t, record.Attributes, "title")
			} else {
				assert.Equal(t, tc.title, record.Attributes["title"])
			}

			inputs, more, err := store.SessionInputs(t.Context(), id, 0, 10)

			require.NoError(t, err)
			assert.False(t, more)
			require.Len(t, inputs, 1)
			assert.Equal(t, tc.text, inputs[0].Content)

			if tc.files {
				assert.Equal(t, in.Files, inputs[0].Files)
			} else {
				assert.Empty(t, inputs[0].Files)
			}
		})
	}
}
