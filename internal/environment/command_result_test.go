package environment

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommandResult_AnOwnEndWinsOverCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, status := range []int{0, 7, 143} {
		output := &commandOutput{next: io.Discard, ending: "ending"}
		_, err := fmt.Fprintf(output, "ending%0*d", CommandStatusDigits, status)
		require.NoError(t, err)
		got, err := commandResult(ctx, output, context.Canceled)
		require.NoError(t, err)
		assert.Equal(t, status, got)
	}
}

func TestCommandResult_ACancellationKeepsTheLastBytes(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var passed bytes.Buffer
	output := &commandOutput{next: &passed, ending: AgentReady + "ending"}
	_, err := output.Write([]byte("last\x00"))
	require.NoError(t, err)
	_, err = commandResult(ctx, output, context.Canceled)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, "last\x00", passed.String())
}
