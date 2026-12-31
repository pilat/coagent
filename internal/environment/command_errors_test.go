package environment

import (
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/logger"
)

func TestCommandErrors_KeepsOneMaskedLine(t *testing.T) {
	logger.SetRedactedValues([]string{"registered-test-value"})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	for name, tc := range map[string]struct{ written, want string }{
		"nothing":                     {written: "", want: ""},
		"last line":                   {written: "first\nlast\n", want: "last"},
		"secret":                      {written: "first\nuses registered-test-value\n", want: "uses [REDACTED]"},
		"secret cut at the beginning": {written: "registered-test-value" + strings.Repeat("x", maxCommandError-5)},
		"line after a cut one":        {written: strings.Repeat("x", maxCommandError) + "\nwhole", want: "whole"},
	} {
		t.Run(name, func(t *testing.T) {
			output := &commandErrors{next: io.Discard}
			_, err := output.Write([]byte(tc.written))
			require.NoError(t, err)
			assert.Equal(t, tc.want, output.finish())
		})
	}
}

func TestCommandErrors_MasksMultilineValuesBeforeTakingTheLastLine(t *testing.T) {
	for _, secret := range []string{
		"registered-first\nregistered-last",
		strings.Repeat("registered-\n", 150) + "registered-ending",
	} {
		logger.SetRedactedValues([]string{secret})
		t.Cleanup(func() { logger.SetRedactedValues(nil) })
		output := &commandErrors{next: io.Discard}
		_, err := output.Write([]byte(strings.Repeat("x", maxCommandError) + "\n" + secret))
		require.NoError(t, err)
		assert.NotContains(t, output.finish(), "registered", "a reason must not expose one line of a masked value")
	}
}
