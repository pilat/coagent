package logger

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSecretScanner(t *testing.T) {
	const secret = "made-up-scanner-secret"
	for _, tc := range []struct {
		name   string
		values []string
		parts  []string
		found  bool
	}{
		{name: "ordinary bytes", values: []string{secret}, parts: []string{"ordinary", " bytes"}},
		{name: "inside a part", values: []string{secret}, parts: []string{"before " + secret + " after"}, found: true},
		{name: "three small parts", values: []string{secret}, parts: []string{secret[:2], secret[2:4], secret[4:]}, found: true},
		{name: "empty part", values: []string{secret}, parts: []string{secret[:3], "", secret[3:]}, found: true},
		{
			name: "shorter overlapping value", values: []string{"short-secret", "prefix-short-secret-suffix"},
			parts: []string{"short-", "secret"}, found: true,
		},
		{
			name: "longer overlapping value", values: []string{"short-secret", "prefix-short-secret-suffix"},
			parts: []string{"prefix-short", "-secret-suffix"}, found: true,
		},
		{name: "empty registry", parts: []string{secret}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			SetRedactedValues(tc.values)
			t.Cleanup(func() { SetRedactedValues(nil) })
			scanner := NewSecretScanner()
			assert.False(t, scanner.Found())

			for _, part := range tc.parts {
				scanner.Write([]byte(part))
			}

			assert.Equal(t, tc.found, scanner.Found())
			scanner.Write([]byte("later bytes"))
			assert.Equal(t, tc.found, scanner.Found())
		})
	}

	for split := 1; split < len(secret); split++ {
		t.Run(fmt.Sprintf("split at byte %d", split), func(t *testing.T) {
			SetRedactedValues([]string{secret})
			t.Cleanup(func() { SetRedactedValues(nil) })
			scanner := NewSecretScanner()
			scanner.Write([]byte("before " + secret[:split]))
			assert.False(t, scanner.Found())
			scanner.Write([]byte(secret[split:] + " after"))
			assert.True(t, scanner.Found())
		})
	}
}
