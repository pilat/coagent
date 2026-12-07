package logger

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRedactTail(t *testing.T) {
	secrets := []string{"first-private-value", "second-private-value"}
	SetRedactedValues(secrets)
	t.Cleanup(func() { SetRedactedValues(nil) })
	raw := "before " + secrets[0] + " between " + secrets[1] + " after"

	for size := 1; size <= len(raw)+5; size++ {
		start := max(0, len(raw)-size)

		for _, secret := range secrets {
			pos := strings.Index(raw, secret)
			if start > pos && start < pos+len(secret) {
				start = pos + len(secret)
			}
		}

		got, omitted := RedactTail(raw, size)
		assert.Equal(t, Redact(raw[start:]), got, "size %d", size)
		assert.Equal(t, len(raw), omitted+len(raw[start:]))
		assert.Equal(t, start, omitted)
	}

	SetRedactedValues(nil)
	got, omitted := RedactTail(raw, 5)
	assert.Equal(t, "after", got)
	assert.Equal(t, len(raw)-5, omitted)

	t.Run("overlapping secrets", func(t *testing.T) {
		SetRedactedValues([]string{"abcdefghijklm", "XYZXYZabcdef"})
		raw := "XYZXYZabcdefghijklm"

		for size := 1; size <= len(raw)+5; size++ {
			got, omitted := RedactTail(raw, size)
			want, start := "", len(raw)
			if size >= len(raw) {
				want, start = Redact(raw), 0
			}

			assert.Equal(t, want, got, "size %d: no split secret suffix", size)
			assert.Equal(t, start, omitted, "size %d: captured offset", size)
		}
	})
}
