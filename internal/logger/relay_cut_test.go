package logger

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRelay_DropsPartialSecretsAfterEarlierMasksShortenTheLine(t *testing.T) {
	var logs bytes.Buffer
	Init(WithConsoleOutput(&logs))
	first := "first-long-test-secret"
	last := "crossing-secret-value"
	SetRedactedValues([]string{first, last})
	t.Cleanup(func() {
		SetRedactedValues(nil)
		Init(WithConsoleOutput(os.Stderr))
	})
	prefix := strings.Repeat(first+" ", 32)
	line := prefix + strings.Repeat("x", RelayBufferSize()-len(prefix)-5) + last
	cut := line[:RelayBufferSize()]
	result := Relay("agent", cut)
	assert.Contains(t, result, "[REDACTED]")
	assert.NotContains(
		t,
		result,
		"cross",
		"partial secret escaped after earlier masks moved the raw cutoff",
	)
	assert.NotContains(t, logs.String(), "cross")
}
