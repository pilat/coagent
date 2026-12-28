package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/llmwire"
)

func TestWithImages_LeavesStoredReferencesUntouched(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "image.png")
	require.NoError(t, os.WriteFile(path, []byte("pixels"), 0o600))
	s := newTestAgent()
	setTestMessages(s, []llmwire.Message{{
		Role: llmwire.RoleUser, Content: "inspect images",
		Images: []llmwire.ImageRef{
			{Path: path, Mime: llmwire.MimeImagePng},
			{Path: path + ".missing", Mime: llmwire.MimeImagePng},
		},
	}})
	resolved := s.withImages(t.Context(), s.ms.getMessages(), []string{"image"})
	assert.Equal(t, []byte("pixels"), resolved[0].Images[0].Data)
	assert.Empty(t, resolved[0].Images[0].OmitReason)
	assert.Nil(t, resolved[0].Images[1].Data)
	assert.Equal(t, llmwire.ImageOmitReasonUnreadable, resolved[0].Images[1].OmitReason)
	for _, ref := range s.ms.getMessages()[0].Images {
		assert.Nil(t, ref.Data)
		assert.Empty(t, ref.OmitReason)
	}
}

// Rows of older sessions name the folder their image was read from.
func TestWithImages_AnOlderSessionsImageStillReachesTheModel(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "image.png")
	require.NoError(t, os.WriteFile(path, []byte("pixels"), 0o600))
	db, store, sessionID := newAttachmentsStore(t)
	s := newTestAgent()
	s.ms = newMessageStore(store, sessionID)
	appendImageToolResult(t.Context(), t, s.ms, "call-1")
	row, err := json.Marshal([]map[string]any{{
		"path": path, "read_root": "/gone", "read_root_id": "1a:2b", "mime": llmwire.MimeImagePng, "size": 6,
	}})
	require.NoError(t, err)
	_, err = db.ExecContext(
		t.Context(),
		`UPDATE messages SET attachments = ? WHERE tool_call_id = 'call-1'`,
		string(row),
	)
	require.NoError(t, err)

	require.NoError(t, s.ms.reloadMessages(t.Context()))
	resolved := s.withImages(t.Context(), s.ms.getMessages(), []string{"image"})
	require.Len(t, resolved[1].Images, 1)
	assert.Equal(t, []byte("pixels"), resolved[1].Images[0].Data)
	assert.Empty(t, resolved[1].Images[0].OmitReason)
}

func TestResolveImage_ReasonPerCheck(t *testing.T) {
	for _, tc := range []struct {
		name       string
		modalities []string
		mime       string
		missing    bool
		wantReason string
	}{
		{
			name: "unknown modalities before type and file", mime: "text/plain", missing: true,
			wantReason: llmwire.ImageOmitReasonNoVision,
		},
		{
			name: "text only before type and file", modalities: []string{"text"}, mime: "text/plain", missing: true,
			wantReason: llmwire.ImageOmitReasonNoVision,
		},
		{
			name: "unsupported type before file", modalities: []string{"image"}, mime: "text/plain", missing: true,
			wantReason: llmwire.ImageOmitReasonUnsupported,
		},
		{
			name: "missing file", modalities: []string{"image"}, mime: llmwire.MimeImagePng, missing: true,
			wantReason: llmwire.ImageOmitReasonUnreadable,
		},
		{name: "pixels", modalities: []string{"text", "image"}, mime: llmwire.MimeImagePng},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "image.png")
			if !tc.missing {
				require.NoError(t, os.WriteFile(path, []byte("pixels"), 0o600))
			}
			ref := llmwire.ImageRef{Path: path, Mime: tc.mime}
			data, reason := resolveImage(tc.modalities, ref, zap.NewNop())
			assert.Equal(t, tc.wantReason, reason)
			if tc.wantReason == "" {
				assert.Equal(t, []byte("pixels"), data)
			} else {
				assert.Nil(t, data)
			}
		})
	}
}
