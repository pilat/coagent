package llmwire

import (
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
)

func TestReadImageMIME_HandlesShortHeads(t *testing.T) {
	for _, test := range []struct {
		name string
		head string
		want string
	}{
		{name: "empty"},
		{name: "incomplete png", head: "\x89PN"},
		{name: "incomplete jpeg", head: "\xff\xd8"},
		{name: "short png", head: "\x89PNG", want: MimeImagePng},
		{name: "short jpeg", head: "\xff\xd8\xff", want: MimeImageJpeg},
		{name: "short gif", head: "GIF8", want: MimeImageGif},
		{name: "webp", head: "RIFF0000WEBP", want: MimeImageWebp},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			reader := iotest.OneByteReader(strings.NewReader(test.head))

			assert.Equal(t, test.want, ReadImageMIME(reader))
		})
	}
}
