package managercontrol

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/controllerapi"
)

type maskingBackend struct{ Backend }

func (maskingBackend) MaskClientText(text string) string {
	return strings.ReplaceAll(text, "registered", "[REDACTED]")
}

func TestConfiguration_MasksWhyAnSSHNameCannotBeUsed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), nil, 0o600))
	applier := configapply.New(
		configops.New(filepath.Join(dir, "config.yaml"), filepath.Join(dir, "secrets")),
		nil,
		nil,
	)
	names := []controllerapi.SSHNameInfo{
		{Name: "gate", Problem: "line 3: registered"},
		{Name: "nas", User: "deploy", Port: "2222"},
	}
	control := New(maskingBackend{}, nil, nil, nil, nil, nil, nil, applier, names).ForManager("operator")

	current, err := control.Configuration(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []controllerapi.SSHNameInfo{
		{Name: "gate", Problem: "line 3: [REDACTED]"},
		{Name: "nas", User: "deploy", Port: "2222"},
	}, current.SSHNames)
}
