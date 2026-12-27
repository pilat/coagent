package main

import (
	"context"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/processsupervisor"
)

func TestProcessSupervisor_UnresolvableDirectoryDisablesLaunch(t *testing.T) {
	t.Setenv("HOME", "")
	core, logs := observer.New(zap.WarnLevel)
	ctx := logger.ToContext(t.Context(), zap.New(core))
	supervisor := newProcessSupervisor(ctx)
	require.NotNil(t, supervisor)
	t.Cleanup(func() { require.NoError(t, supervisor.CancelAll(context.Background())) })
	_, err := supervisor.Session(nil, 1, 1).
		Start(ctx, processsupervisor.Spec{}, func(context.Context) (*exec.Cmd, error) {
			t.Fatal("an unavailable process directory must refuse before launching")
			return nil, nil
		})
	require.EqualError(t, err, "process output directory is unavailable")
	require.Len(t, logs.FilterMessage("process_output_dir").All(), 1)
	require.Equal(t, zap.WarnLevel, logs.FilterMessage("process_output_dir").All()[0].Level)
}
