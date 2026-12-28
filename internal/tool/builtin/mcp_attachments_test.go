package builtin

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/mcp"
	"github.com/pilat/coagent/internal/safefile"
)

func TestMCPAttachmentSinkStoresALoadableImage(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root, err := coagenthome.ProcessProjectDir(9)
	require.NoError(t, err)
	imageBytes := testMCPPNG(t)
	sink := &mcpAttachmentSink{projectID: 9, sessionID: 17}
	attachment, err := sink.Store(mcp.BinaryPart{Kind: "image", MIME: "image/png", Data: imageBytes})
	require.NoError(t, err)
	require.NotNil(t, attachment.Image)
	assert.Equal(t, 2, attachment.Image.Width)
	assert.Equal(t, 1, attachment.Image.Height)
	assert.NotEmpty(t, attachment.Image.Digest)
	assert.NotContains(t, attachment.Note, attachment.Image.Path)
	assert.True(t, strings.HasPrefix(attachment.Image.Path, filepath.Join(root, coagenthome.MCPAttachmentsDirName)))
	info, err := os.Stat(attachment.Image.Path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	loaded, err := safefile.ReadRegular(attachment.Image.Path)
	require.NoError(t, err)
	assert.Equal(t, imageBytes, loaded)
}

func TestMCPAttachmentSinkRejectsUnsupportedAndOversizedImages(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	sink := &mcpAttachmentSink{projectID: 2, sessionID: 3}
	for _, part := range []mcp.BinaryPart{
		{Kind: "image", MIME: "image/png", Data: []byte("bad")},
		{Kind: "image", MIME: "image/jpeg", Data: testMCPPNG(t)},
		{Kind: "image", MIME: "image/png", Data: append(testMCPPNG(t), make([]byte, llmwire.MaxImageBytes)...)},
		{Kind: "audio", MIME: "audio/wav", Data: []byte("sound")},
	} {
		attachment, storeErr := sink.Store(part)
		require.NoError(t, storeErr)
		assert.Nil(t, attachment.Image)
		assert.Contains(t, attachment.Note, "bytes")
		assert.Contains(t, attachment.Note, part.MIME)
	}
}

func testMCPPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var out bytes.Buffer
	require.NoError(t, png.Encode(&out, img))
	return out.Bytes()
}
