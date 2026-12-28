package builtin

import (
	"context"
	"fmt"
	"image"
	// Decoders for the stdlib-decodable formats: DecodeConfig reads headers only.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/tool"
)

// sniffImageMIME returns the canonical wire MIME for files whose magic bytes
// match, or "" otherwise. Sniffs bytes, never extensions.
func sniffImageMIME(file *os.File) string {
	_, _ = file.Seek(0, 0)

	return llmwire.ReadImageMIME(file)
}

// Header-only decoding leaves unsupported dimensions absent; token estimation uses size.
func imageDimensions(file *os.File) (int, int) {
	_, _ = file.Seek(0, 0)

	cfg, _, err := image.DecodeConfig(file)
	if err != nil {
		return 0, 0
	}

	return cfg.Width, cfg.Height
}

// readImage renders a supported image as a Result carrying the image ref. The
// branch ignores offset/limit entirely: pixels have no line pagination.
func (t *readTool) readImage(
	ctx context.Context,
	filePath string,
	file *os.File,
	info os.FileInfo,
	mime string,
) (*tool.Result, error) {
	log := logger.Ctx(ctx).Named("tool.read")

	if info.Size() > llmwire.MaxImageBytes {
		return nil, fmt.Errorf(
			"cannot read image %s: %d bytes exceeds the %d byte limit; resize or convert it first",
			filePath, info.Size(), llmwire.MaxImageBytes,
		)
	}

	title := relativeTitle(t.workDir, filePath)
	width, height := imageDimensions(file)

	log.Debug("image_read", zap.String("filePath", filePath), zap.String("mime", mime))

	return &tool.Result{
		Title: title,
		Output: fmt.Sprintf(
			"<image>\npath: %s\ntype: %s\nsize: %d bytes\n</image>\n(Image attached to this result for viewing)",
			title, mime, info.Size(),
		),
		Metadata: map[string]any{"mime": mime},
		Images: []llmwire.ImageRef{{
			Path: canonicalExistingPath(filePath), Mime: mime, Size: info.Size(), Width: width, Height: height,
		}},
	}, nil
}
