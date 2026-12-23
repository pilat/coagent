package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/environment"
)

func TestAgentMode_RefusedOffLinux(t *testing.T) {
	guardian := func([]string) (bool, error) {
		t.Fatal("an unsupported platform reached a hidden mode")
		return false, nil
	}
	dispatcher := func(context.Context, []string) int {
		t.Fatal("an unsupported platform reached command dispatch")
		return exitOK
	}
	require.Equal(t, exitError, runWith("darwin", []string{environment.AgentMode}, guardian, dispatcher))
}
