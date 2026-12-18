package builtin

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/tool"
)

func TestStackConfig_UsesConcreteProcessSupervisorView(t *testing.T) {
	t.Parallel()
	field, found := reflect.TypeFor[StackConfig]().FieldByName("Processes")
	require.True(t, found)
	want := reflect.TypeFor[*processsupervisor.Processes]()
	if field.Type != want {
		t.Fatalf("process capability type = %v; want %v", field.Type, want)
	}
}

func TestProcessTools_NilViewLeavesDirectBashAvailable(t *testing.T) {
	registry := tool.NewRegistry()
	mutator, err := newFileMutator(false, nil)
	require.NoError(t, err)
	transports := registerCoreTools(
		registry, t.TempDir(), nil, nil, nil, nil, nil, &bashRunnerStub{}, mutator, nil, nil, nil, nil,
	)
	t.Cleanup(func() {
		for _, transport := range transports {
			transport.CloseIdleConnections()
		}
	})
	assert.Nil(t, registry.Get(tool.IDCancelProcess))
	assert.Nil(t, registry.Get("bash").(*bashTool).process)
	assert.Nil(t, registry.Get("tail").(*tailTool).process)
	running, available := runningProcesses(context.Background(), nil)
	assert.Nil(t, running)
	assert.False(t, available)
	cause := errors.New("missing output")
	assert.Same(t, cause, runningError(context.Background(), nil, cause))
	bash := registry.Get("bash")
	result, err := bash.Execute(t.Context(), []byte(`{"command":"printf direct"}`))
	require.NoError(t, err)
	assert.Equal(t, "direct", result.Output)
	_, err = bash.Execute(t.Context(), []byte(`{"command":"true","background":true}`))
	require.EqualError(t, err, "background mode is unavailable: no process service")
}
