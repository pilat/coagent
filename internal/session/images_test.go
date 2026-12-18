package session

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/llmwire"
)

type imageReadAuthorizer struct {
	err   error
	calls int
	path  string
	root  string
}

func (a *imageReadAuthorizer) AuthorizeRead(path, root string) error {
	a.calls++
	a.path, a.root = path, root
	return a.err
}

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

func TestResolveImage_ReasonPerCheck(t *testing.T) {
	for _, tc := range []struct {
		name       string
		modalities []string
		mime       string
		missing    bool
		denied     bool
		wantReason string
		wantCalls  int
	}{
		{
			name: "unknown modalities before type and access", mime: "text/plain", missing: true, denied: true,
			wantReason: llmwire.ImageOmitReasonNoVision,
		},
		{
			name: "text only before type and access", modalities: []string{"text"}, mime: "text/plain", missing: true, denied: true,
			wantReason: llmwire.ImageOmitReasonNoVision,
		},
		{
			name: "unsupported type before access", modalities: []string{"image"}, mime: "text/plain", missing: true, denied: true,
			wantReason: llmwire.ImageOmitReasonUnsupported,
		},
		{
			name: "revoked access", modalities: []string{"image"}, mime: llmwire.MimeImagePng, denied: true,
			wantReason: llmwire.ImageOmitReasonUnreadable, wantCalls: 1,
		},
		{
			name: "missing file", modalities: []string{"image"}, mime: llmwire.MimeImagePng, missing: true,
			wantReason: llmwire.ImageOmitReasonUnreadable, wantCalls: 1,
		},
		{name: "pixels", modalities: []string{"text", "image"}, mime: llmwire.MimeImagePng, wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "image.png")
			if !tc.missing {
				require.NoError(t, os.WriteFile(path, []byte("pixels"), 0o600))
			}
			authorizer := &imageReadAuthorizer{}
			if tc.denied {
				authorizer.err = errors.New("access revoked")
			}
			ref := llmwire.ImageRef{Path: path, Mime: tc.mime}
			data, reason := resolveImage(tc.modalities, ref, authorizer, zap.NewNop())
			assert.Equal(t, tc.wantReason, reason)
			assert.Equal(t, tc.wantCalls, authorizer.calls)
			if tc.wantCalls != 0 {
				assert.Equal(t, ref.Path, authorizer.path)
				assert.Equal(t, ref.ReadRootID, authorizer.root)
			}
			if tc.wantReason == "" {
				assert.Equal(t, []byte("pixels"), data)
			} else {
				assert.Nil(t, data)
			}
		})
	}
}
