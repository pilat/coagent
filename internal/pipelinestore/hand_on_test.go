package pipelinestore

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/logger"
)

func TestHandOn_BoundsMaskedText(t *testing.T) {
	for _, tc := range []struct {
		name string
		text string
	}{
		{name: "ascii", text: strings.Repeat("x", HandedOnBytes+1)},
		{name: "multibyte", text: strings.Repeat("€", HandedOnBytes/3) + "x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, cut := handOn(tc.text, false)
			assert.LessOrEqual(t, len(text), HandedOnBytes)
			assert.True(t, utf8.ValidString(text))
			assert.True(t, cut)
			assert.True(t, strings.HasSuffix(text, "x"))
		})
	}

	t.Run("a short registered value expands when masked", func(t *testing.T) {
		secret := strings.Repeat("z", 3)
		logger.SetRedactedValues([]string{secret})
		t.Cleanup(func() { logger.SetRedactedValues(nil) })
		text, cut := handOn(strings.Repeat(secret+" ", HandedOnBytes/4), false)
		assert.LessOrEqual(t, len(text), HandedOnBytes)
		assert.True(t, utf8.ValidString(text))
		assert.True(t, cut)
		assert.NotContains(t, text, secret)
		assert.Contains(t, text, logger.Redact(secret))
	})
}
