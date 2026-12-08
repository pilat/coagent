package llmwire

import (
	"bytes"
	"io"
)

// MaxImageBytes keeps base64 images within the strictest provider's 5 MiB limit.
const MaxImageBytes = 3932160

// ImageMIME recognizes the canonical image set by bytes rather than a filename.
func ImageMIME(head []byte) string {
	switch {
	case bytes.HasPrefix(head, []byte{0x89, 'P', 'N', 'G'}):
		return MimeImagePng
	case bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}):
		return MimeImageJpeg
	case bytes.HasPrefix(head, []byte("GIF8")):
		return MimeImageGif
	case len(head) >= 12 && bytes.HasPrefix(head, []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")):
		return MimeImageWebp
	default:
		return ""
	}
}

// ReadImageMIME sniffs at most twelve bytes, including a short head ending at EOF.
func ReadImageMIME(reader io.Reader) string {
	var head [12]byte
	n, _ := io.ReadFull(reader, head[:])

	return ImageMIME(head[:n])
}
