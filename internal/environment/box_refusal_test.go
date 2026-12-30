package environment

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/logger"
)

func TestBoxChanges_LeaveRefusalMaskingToTheController(t *testing.T) {
	f := newBoxFixture(t)
	startup := strings.Repeat("startup", 3)
	current := startup + strings.Repeat("current", 3)
	logger.SetRedactedValues([]string{startup})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	f.marker(t, "fail-ps", "engine refused "+current)
	for name, call := range map[string]func() error{
		"create":  func() error { return f.service.CreateBox(t.Context(), 7, f.folder) },
		"replace": func() error { return f.service.ReplaceBox(t.Context(), 7, f.folder) },
		"remove":  func() error { return f.service.RemoveBox(t.Context(), 7, f.folder, true) },
	} {
		t.Run(name, func(t *testing.T) {
			err := call()
			require.Error(t, err)
			assert.Contains(t, err.Error(), current)
			assert.NotContains(t, err.Error(), "[REDACTED]")
		})
	}
}
